-- The operator verifies provenance before setting doctorine.legacy_owner_id.
-- Serialize the check with account changes and all legacy writers.
LOCK users, illnesses, examinations, examination_results, result_definitions,
     supplements, documents, test_orders, test_order_history, treatment_events,
     weight_entries IN ACCESS EXCLUSIVE MODE;

DO $$
DECLARE
    legacy integer := NULLIF(current_setting('doctorine.legacy_owner_id', true), '')::integer;
    tab text;
BEGIN
    IF EXISTS (SELECT FROM illnesses UNION ALL SELECT FROM examinations
        UNION ALL SELECT FROM result_definitions UNION ALL SELECT FROM supplements
        UNION ALL SELECT FROM documents UNION ALL SELECT FROM test_orders
        UNION ALL SELECT FROM weight_entries WHERE owner_id IS NULL) THEN
        IF legacy IS NULL OR legacy <= 0 OR (SELECT count(*) FROM users) <> 1
            OR NOT EXISTS (SELECT FROM users WHERE id=legacy AND is_admin) THEN
            RAISE EXCEPTION 'Legacy ownership unverified. Stop and follow the account migration runbook.';
        END IF;
        IF EXISTS (SELECT FROM examination_results r JOIN documents d ON d.id=r.source_document_id
                   WHERE r.source_sha256 IS DISTINCT FROM d.sha256_hex)
           OR EXISTS (SELECT FROM test_orders o CROSS JOIN LATERAL unnest(o.evidence_ids) AS evidence(id)
                      WHERE o.status='completed' AND NOT EXISTS (SELECT FROM examinations e WHERE e.id=evidence.id)) THEN
            RAISE EXCEPTION 'Legacy evidence inconsistent. Review the offline copy before proceeding.';
        END IF;
        UPDATE weight_entries SET owner_id=legacy WHERE owner_id IS NULL;
    ELSE
        legacy := NULL;
    END IF;
    -- A temporary constant default preserves audit revisions and timestamps.
    FOREACH tab IN ARRAY ARRAY['illnesses','examinations','examination_results',
        'result_definitions','supplements','documents','test_orders'] LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN owner_id integer DEFAULT %L NOT NULL REFERENCES users(id) ON DELETE CASCADE',tab,legacy);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN owner_id DROP DEFAULT',tab);
        EXECUTE format('CREATE UNIQUE INDEX %I ON %I(owner_id,id)',tab || '_owner_id',tab);
    END LOOP;
END $$;

ALTER TABLE users ADD CHECK (id > 0);
ALTER TABLE weight_entries ALTER COLUMN owner_id SET NOT NULL;
ALTER TABLE result_definitions DROP CONSTRAINT result_definitions_test_key_key,
    ADD UNIQUE (owner_id,test_key);

ALTER TABLE documents
    DROP CONSTRAINT documents_illness_id_fkey,
    DROP CONSTRAINT documents_examination_id_fkey,
    ADD FOREIGN KEY (owner_id,illness_id) REFERENCES illnesses(owner_id,id) ON DELETE SET NULL (illness_id),
    ADD FOREIGN KEY (owner_id,examination_id) REFERENCES examinations(owner_id,id) ON DELETE SET NULL (examination_id),
    ADD CHECK (storage_name NOT IN ('','.','..') AND position('/' IN storage_name)=0);

ALTER TABLE examination_results
    DROP CONSTRAINT unique_report_result,
    ADD CONSTRAINT unique_report_result UNIQUE (owner_id,source_sha256,source_page,source_exam_date,test_key),
    DROP CONSTRAINT examination_results_examination_id_fkey,
    DROP CONSTRAINT examination_results_definition_id_fkey,
    DROP CONSTRAINT examination_results_source_document_id_fkey,
    ADD FOREIGN KEY (owner_id,examination_id) REFERENCES examinations(owner_id,id) ON DELETE CASCADE,
    ADD FOREIGN KEY (owner_id,definition_id) REFERENCES result_definitions(owner_id,id) ON DELETE SET NULL (definition_id),
    ADD FOREIGN KEY (owner_id,source_document_id) REFERENCES documents(owner_id,id) ON DELETE SET NULL (source_document_id);

ALTER TABLE treatment_events
    DROP CONSTRAINT treatment_events_user_id_fkey,
    DROP CONSTRAINT treatment_events_document_id_fkey,
    ADD FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    ADD FOREIGN KEY (user_id,document_id) REFERENCES documents(owner_id,id) ON DELETE SET NULL (document_id);

ALTER TABLE test_orders
    DROP CONSTRAINT test_orders_request_key_key,
    ADD UNIQUE (owner_id,request_key),
    DROP CONSTRAINT test_orders_previous_id_fkey,
    DROP CONSTRAINT test_orders_examination_id_fkey,
    ADD FOREIGN KEY (owner_id,previous_id) REFERENCES test_orders(owner_id,id),
    ADD FOREIGN KEY (owner_id,examination_id) REFERENCES examinations(owner_id,id) ON DELETE SET NULL (examination_id);
ALTER TABLE test_order_history DROP CONSTRAINT test_order_history_order_id_fkey,
    ADD FOREIGN KEY (order_id) REFERENCES test_orders(id) ON DELETE CASCADE;

-- Persist cleanup in the same commit as erasure. Never keep document contents.
CREATE TABLE pending_file_deletions (
    owner_id integer NOT NULL,
    storage_name text PRIMARY KEY
);
CREATE FUNCTION queue_file_removal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO pending_file_deletions VALUES (OLD.owner_id,OLD.storage_name);
    RETURN OLD;
END $$;
CREATE TRIGGER deleted_document AFTER DELETE ON documents
    FOR EACH ROW EXECUTE FUNCTION queue_file_removal();

-- Keep a restart from provisioning a deleted installation administrator.
CREATE TABLE admin_bootstrap_disabled (
    disabled boolean PRIMARY KEY CHECK (disabled)
);

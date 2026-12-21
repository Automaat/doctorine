ALTER TABLE test_orders
    ADD COLUMN requirements jsonb,
    ADD COLUMN cadence_months integer NOT NULL DEFAULT 0 CHECK (cadence_months BETWEEN 0 AND 1200),
    ADD COLUMN manual_only boolean NOT NULL DEFAULT false,
    ADD COLUMN preparation text NOT NULL DEFAULT '',
    ADD COLUMN date_source text NOT NULL DEFAULT 'Order',
    ADD COLUMN previous_id integer REFERENCES test_orders(id),
    ADD COLUMN completed_on date,
    ADD COLUMN evidence_ids integer[] NOT NULL DEFAULT '{}',
    ADD COLUMN revision integer NOT NULL DEFAULT 1,
    ADD COLUMN request_key text UNIQUE,
    ADD COLUMN request_payload jsonb;

CREATE UNIQUE INDEX test_orders_successor ON test_orders(previous_id) WHERE status <> 'canceled';

UPDATE test_orders AS o
SET completed_on = e.exam_date, evidence_ids = ARRAY[e.id]
FROM examinations AS e
WHERE o.status = 'completed' AND o.examination_id = e.id;

CREATE TABLE test_order_history (
    order_id integer NOT NULL REFERENCES test_orders(id),
    revision integer NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now(),
    snapshot jsonb NOT NULL,
    PRIMARY KEY (order_id, revision)
);

INSERT INTO test_order_history (order_id, revision, snapshot)
SELECT id, revision, to_jsonb(o) - 'request_key' - 'request_payload' FROM test_orders o;

CREATE FUNCTION record_order_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.revision := OLD.revision + 1;
    NEW.updated_at := now() AT TIME ZONE 'utc';
    RETURN NEW;
END $$;
CREATE TRIGGER order_revision BEFORE UPDATE ON test_orders
    FOR EACH ROW EXECUTE FUNCTION record_order_change();

CREATE FUNCTION audit_order_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO test_order_history (order_id, revision, snapshot)
    VALUES (NEW.id, NEW.revision, to_jsonb(NEW) - 'request_key' - 'request_payload');
    RETURN NEW;
END $$;
CREATE TRIGGER order_history AFTER INSERT OR UPDATE ON test_orders
    FOR EACH ROW EXECUTE FUNCTION audit_order_change();

-- A deleted document invalidates a combined panel too. Keep later, independently
-- completed cycles and explicit cancellations intact.
CREATE FUNCTION invalidate_order_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    affected integer;
BEGIN
    -- CompleteMatching takes the same transaction lock after locking evidence.
    -- Successor IDs need not follow the order of the original requests.
    PERFORM pg_advisory_xact_lock('test_orders'::regclass::bigint);
    PERFORM id FROM test_orders
        WHERE (status = 'completed' AND OLD.id = ANY(evidence_ids))
           OR previous_id IN (
               SELECT id FROM test_orders WHERE status = 'completed' AND OLD.id = ANY(evidence_ids)
           )
        ORDER BY id FOR UPDATE;

    FOR affected IN
        SELECT id FROM test_orders WHERE status = 'completed' AND OLD.id = ANY(evidence_ids)
        ORDER BY id
    LOOP
        UPDATE test_orders SET
            status = CASE WHEN EXISTS (
                SELECT 1 FROM test_orders WHERE previous_id = affected
                    AND (status = 'completed' OR (status = 'canceled' AND date_source <> 'Evidence removed'))
            ) THEN 'canceled' ELSE 'requested' END,
            completed_on = NULL, evidence_ids = '{}', examination_id = NULL
            WHERE id = affected;
        UPDATE test_orders SET status = 'canceled', date_source = 'Evidence removed'
            WHERE previous_id = affected AND status = 'requested';
    END LOOP;
    RETURN OLD;
END $$;
CREATE TRIGGER order_evidence_deleted BEFORE DELETE ON examinations
    FOR EACH ROW EXECUTE FUNCTION invalidate_order_evidence();

---- create above / drop below ----

DROP TRIGGER order_evidence_deleted ON examinations;
DROP FUNCTION invalidate_order_evidence();
DROP TRIGGER order_history ON test_orders;
DROP FUNCTION audit_order_change();
DROP TRIGGER order_revision ON test_orders;
DROP FUNCTION record_order_change();
DROP TABLE test_order_history;
DROP INDEX test_orders_successor;
ALTER TABLE test_orders
    DROP COLUMN requirements, DROP COLUMN cadence_months, DROP COLUMN manual_only,
    DROP COLUMN preparation, DROP COLUMN date_source, DROP COLUMN previous_id,
    DROP COLUMN completed_on, DROP COLUMN evidence_ids, DROP COLUMN revision,
    DROP COLUMN request_key, DROP COLUMN request_payload;

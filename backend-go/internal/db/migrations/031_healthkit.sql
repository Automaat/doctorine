CREATE TABLE healthkit_streams (
    owner_id integer NOT NULL,
    metric text NOT NULL,
    sync_client_id integer NOT NULL,
    consent_revision integer NOT NULL CHECK (consent_revision > 0),
    cursor bigint NOT NULL CHECK (cursor > 0),
    batch_id uuid NOT NULL,
    last_batch bytea NOT NULL,
    last_sync timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (owner_id, sync_client_id, metric),
    FOREIGN KEY (owner_id, sync_client_id) REFERENCES sync_clients(owner_id, id) ON DELETE CASCADE
);

-- A receipt and its sample revisions commit together. Never infer the
-- original grant from whichever client is active when a reading is queried.
ALTER TABLE measurement_samples
    ADD COLUMN healthkit_client_id integer,
    ADD CHECK ((source_id = 'healthkit') = (healthkit_client_id IS NOT NULL)),
    ADD FOREIGN KEY (owner_id, healthkit_client_id, metric)
        REFERENCES healthkit_streams(owner_id, sync_client_id, metric)
        DEFERRABLE INITIALLY DEFERRED;

---- create above / drop below ----

DELETE FROM measurement_sources WHERE source_id = 'healthkit' AND profile = 'personal';
ALTER TABLE measurement_samples DROP COLUMN healthkit_client_id;
DROP TABLE healthkit_streams;

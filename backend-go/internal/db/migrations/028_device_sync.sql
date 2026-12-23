CREATE TABLE sync_clients (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    scopes jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL DEFAULT clock_timestamp() + interval '30 days',
    revoked_at timestamptz,
    last_sync timestamptz,
    cursor bigint NOT NULL DEFAULT 0 CHECK (cursor >= 0),
    last_batch bytea,
    UNIQUE (owner_id, id)
);

ALTER TABLE journal_entries
    ADD COLUMN sync_client_id integer,
    ADD COLUMN owner_edit boolean NOT NULL DEFAULT false,
    ADD FOREIGN KEY (owner_id, sync_client_id) REFERENCES sync_clients(owner_id, id);

CREATE TABLE sync_aggregates (
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sync_client_id integer NOT NULL,
    owner_edit boolean NOT NULL,
    FOREIGN KEY (owner_id, sync_client_id) REFERENCES sync_clients(owner_id, id),
    family text NOT NULL,
    local_day date NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    payload jsonb NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (owner_id, family, local_day, revision)
);

---- create above / drop below ----

DROP TABLE sync_aggregates;
ALTER TABLE journal_entries DROP COLUMN sync_client_id, DROP COLUMN owner_edit;
DROP TABLE sync_clients;

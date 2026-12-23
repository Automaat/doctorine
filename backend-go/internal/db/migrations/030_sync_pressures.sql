CREATE TABLE sync_pressures (
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sync_client_id integer NOT NULL,
    owner_edit boolean NOT NULL,
    FOREIGN KEY (owner_id, sync_client_id) REFERENCES sync_clients(owner_id, id),
    monitor_id uuid NOT NULL,
    reading_id text NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    local_day date,
    payload jsonb NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (owner_id, monitor_id, reading_id, revision)
);

CREATE INDEX sync_pressures_day ON sync_pressures (owner_id, local_day);

---- create above / drop below ----

DROP TABLE sync_pressures;

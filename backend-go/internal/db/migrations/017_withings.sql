CREATE TABLE withings_connections (
    owner_id integer PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    state_hash bytea,
    state_until timestamptz,
    profile text UNIQUE,
    credentials bytea,
    last_update bigint NOT NULL DEFAULT 0,
    pending_update bigint NOT NULL DEFAULT 0,
    next_offset bigint NOT NULL DEFAULT 0,
    incomplete integer NOT NULL DEFAULT 0,
    retry_at timestamptz,
    denied boolean NOT NULL DEFAULT false,
    CHECK ((pending_update = 0 AND next_offset = 0)
        OR (pending_update > 0 AND pending_update >= last_update AND next_offset > 0)),
    CHECK ((profile IS NULL) = (credentials IS NULL)),
    CHECK ((state_hash IS NULL) = (state_until IS NULL))
);

---- create above / drop below ----

DROP TABLE withings_connections;

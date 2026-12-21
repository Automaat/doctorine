CREATE TABLE withings_connections (
    owner_id integer PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    state_hash bytea,
    state_until timestamptz,
    profile text UNIQUE,
    credentials bytea,
    last_update bigint NOT NULL DEFAULT 0,
    incomplete integer NOT NULL DEFAULT 0,
    retry_at timestamptz,
    denied boolean NOT NULL DEFAULT false,
    CHECK ((profile IS NULL) = (credentials IS NULL)),
    CHECK ((state_hash IS NULL) = (state_until IS NULL))
);

---- create above / drop below ----

DROP TABLE withings_connections;

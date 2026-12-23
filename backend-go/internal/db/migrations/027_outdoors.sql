CREATE TABLE outdoor_catalog (
    area_id text PRIMARY KEY,
    signature bytea NOT NULL
);

CREATE TABLE outdoor_settings (
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose text NOT NULL CHECK (purpose IN ('weather','air')),
    area_id text REFERENCES outdoor_catalog(area_id),
    revision integer NOT NULL DEFAULT 0,
    PRIMARY KEY (owner_id, purpose)
);

CREATE TABLE outdoor_days (
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose text NOT NULL CHECK (purpose IN ('weather','air')),
    local_day date NOT NULL,
    revision integer NOT NULL DEFAULT 0,
    attempted_at timestamptz NOT NULL,
    fetched_at timestamptz,
    payload jsonb,
    withdrawn boolean NOT NULL DEFAULT false,
    PRIMARY KEY (owner_id, purpose, local_day),
    CHECK ((payload IS NULL) = (fetched_at IS NULL))
);

---- create above / drop below ----

DROP TABLE outdoor_days;
DROP TABLE outdoor_settings;
DROP TABLE outdoor_catalog;

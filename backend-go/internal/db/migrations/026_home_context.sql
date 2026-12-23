CREATE TABLE home_context_sync (
    owner_id integer NOT NULL REFERENCES home_assistant ON DELETE CASCADE,
    purpose text NOT NULL CHECK (purpose IN ('presence','temperature','humidity','light')),
    daily_revision integer,
    mapping_id text NOT NULL,
    series_id bigint GENERATED ALWAYS AS IDENTITY,
    state text CHECK (state IN ('ok','missing','denied','failed')),
    checked_at timestamptz,
    PRIMARY KEY (owner_id,purpose,series_id),
    UNIQUE (owner_id,purpose,mapping_id)
);

CREATE TABLE home_context_points (
    owner_id integer NOT NULL,
    purpose text NOT NULL,
    series_id bigint NOT NULL,
    observed_at timestamptz NOT NULL,
    local_day date NOT NULL,
    presence text,
    value double precision,
    PRIMARY KEY (owner_id,purpose,series_id,observed_at),
    FOREIGN KEY (owner_id,purpose,series_id) REFERENCES home_context_sync ON DELETE CASCADE,
    CHECK (CASE WHEN purpose='presence'
        THEN presence IS NOT NULL AND presence IN ('home','away','unknown') AND value IS NULL
        ELSE presence IS NULL END)
);

---- create above / drop below ----

DROP TABLE home_context_points, home_context_sync;

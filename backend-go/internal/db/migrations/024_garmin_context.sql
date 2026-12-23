CREATE TABLE garmin_context (
    owner_id integer NOT NULL,
    source_id text NOT NULL CHECK (source_id = 'garmin-personal'),
    profile text NOT NULL,
    group_id text NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    day date NOT NULL,
    kind text NOT NULL CHECK (kind IN ('sleep', 'activity')),
    category text CHECK (category IS NULL OR (kind = 'activity' AND category IN (
        'running', 'walking', 'cycling', 'swimming', 'hiking', 'strength_training',
        'yoga', 'cardio', 'rowing', 'elliptical', 'skiing', 'multisport'
    ))),
    started_at timestamptz NOT NULL,
    ended_at timestamptz NOT NULL CHECK (ended_at > started_at),
    start_offset_minutes smallint CHECK (start_offset_minutes BETWEEN -720 AND 840),
    end_offset_minutes smallint CHECK (end_offset_minutes BETWEEN -720 AND 840),
    start_provenance text NOT NULL CHECK (start_provenance IN ('device', 'profile', 'unknown')),
    end_provenance text NOT NULL CHECK (end_provenance IN ('device', 'profile', 'unknown')),
    CHECK ((start_provenance = 'unknown') = (start_offset_minutes IS NULL)),
    CHECK ((end_provenance = 'unknown') = (end_offset_minutes IS NULL)),
    PRIMARY KEY (owner_id, source_id, profile, group_id),
    FOREIGN KEY (owner_id, source_id, profile) REFERENCES measurement_sources ON DELETE CASCADE
);

CREATE INDEX garmin_context_day ON garmin_context (owner_id, day);

---- create above / drop below ----

DROP TABLE garmin_context;

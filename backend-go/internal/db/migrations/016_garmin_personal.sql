-- One personal connection per installation. Credentials stay with the operator.
CREATE TABLE garmin_personal (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    profile text NOT NULL,
    account text NOT NULL,
    generation text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    next_sync timestamptz NOT NULL DEFAULT now(),
    backfill boolean NOT NULL DEFAULT true,
    revision bigint NOT NULL DEFAULT 0
);

---- create above / drop below ----

DROP TABLE garmin_personal;

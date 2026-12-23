CREATE TABLE source_consents (
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source text NOT NULL,
    purpose text NOT NULL,
    granted boolean NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, source, purpose)
);

CREATE TABLE journal_entries (
    owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source text NOT NULL,
    client_id text NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    observed_at timestamptz NOT NULL,
    local_day date NOT NULL,
    withdrawn boolean NOT NULL,
    payload jsonb NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, source, client_id, revision)
);

CREATE INDEX journal_days ON journal_entries(owner_id, local_day, observed_at);

---- create above / drop below ----

DROP TABLE journal_entries;
DROP TABLE source_consents;

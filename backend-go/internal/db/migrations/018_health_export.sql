CREATE TABLE health_export_connections (
    owner_id integer PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash text UNIQUE,
    expires_at timestamptz NOT NULL,
    metrics text[] NOT NULL CHECK (cardinality(metrics) > 0),
    timezone text NOT NULL,
    last_sync timestamptz
);

---- create above / drop below ----

-- Remove this adapter's data before dropping its ownership records.
DELETE FROM measurement_sources WHERE source_id = 'health-auto-export' AND profile = 'personal';
DROP TABLE health_export_connections;

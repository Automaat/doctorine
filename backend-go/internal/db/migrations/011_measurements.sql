ALTER TABLE weight_entries
	ADD COLUMN owner_id integer REFERENCES users(id) ON DELETE CASCADE,
	DROP CONSTRAINT weight_entries_measured_on_key,
	ADD UNIQUE (owner_id, measured_on);

-- Prior versions had no owner. Never guess between accounts.
UPDATE weight_entries SET owner_id = (SELECT min(id) FROM users)
WHERE (SELECT count(*) FROM users) = 1;

CREATE TABLE measurement_sources (
	owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	source_id text NOT NULL CHECK (source_id <> 'manual'),
	profile text NOT NULL,
	priority integer NOT NULL CHECK (priority > 0),
	PRIMARY KEY (owner_id, source_id, profile)
);

CREATE TABLE measurement_samples (
	owner_id integer NOT NULL,
	source_id text NOT NULL,
	profile text NOT NULL,
	sample_id text NOT NULL,
	revision bigint NOT NULL CHECK (revision > 0),
	metric text NOT NULL,
	definition text NOT NULL,
	unit text NOT NULL,
	value double precision NOT NULL,
	observed_at timestamptz NOT NULL,
	ended_at timestamptz CHECK (ended_at > observed_at),
	timezone text NOT NULL,
	local_day date NOT NULL,
	quality text NOT NULL,
	room_id text NOT NULL,
	group_id text NOT NULL,
	PRIMARY KEY (owner_id, source_id, profile, sample_id, revision),
	FOREIGN KEY (owner_id, source_id, profile)
		REFERENCES measurement_sources ON DELETE CASCADE
);

CREATE INDEX measurement_samples_day ON measurement_samples (owner_id, local_day);

CREATE TABLE measurement_health (
	owner_id integer NOT NULL,
	source_id text NOT NULL,
	profile text NOT NULL,
	metric text NOT NULL,
	state text NOT NULL CHECK (state IN ('ok', 'missing', 'unsupported', 'denied', 'failed')),
	checked_at timestamptz NOT NULL,
	last_success timestamptz,
	PRIMARY KEY (owner_id, source_id, profile, metric),
	FOREIGN KEY (owner_id, source_id, profile)
		REFERENCES measurement_sources ON DELETE CASCADE
);

---- create above / drop below ----

-- Refuse an ambiguous downgrade before discarding owner information.
ALTER TABLE weight_entries ADD UNIQUE (measured_on);
ALTER TABLE weight_entries DROP COLUMN owner_id;
DROP TABLE measurement_health, measurement_samples;
DROP TABLE measurement_sources;

ALTER TABLE measurement_samples ADD COLUMN session_id text NOT NULL DEFAULT '';

CREATE TABLE blood_pressure_entries (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	owner_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	observed_at timestamptz NOT NULL,
	timezone text NOT NULL,
	local_day date NOT NULL,
	session_id text NOT NULL,
	systolic double precision NOT NULL CHECK (systolic > 0 AND systolic < 1000),
	diastolic double precision NOT NULL CHECK (diastolic > 0 AND diastolic < 1000),
	pulse double precision CHECK (pulse > 0 AND pulse < 1000)
);

CREATE INDEX blood_pressure_day ON blood_pressure_entries (owner_id, local_day);

---- create above / drop below ----

DROP TABLE blood_pressure_entries;
ALTER TABLE measurement_samples DROP COLUMN session_id;

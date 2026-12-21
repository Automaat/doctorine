CREATE TABLE treatment_events (
	id serial NOT NULL,
	revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
	user_id integer NOT NULL REFERENCES users(id),
	name varchar(200) NOT NULL,
	kind text NOT NULL CHECK (kind IN ('start', 'change', 'stop')),
	effective_on date,
	instructions varchar(4000) NOT NULL,
	document_id integer REFERENCES documents(id) ON DELETE SET NULL,
	recorded_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (id, revision)
);

CREATE INDEX ix_treatment_events_user ON treatment_events (user_id, id, revision DESC);
CREATE INDEX ix_treatment_events_document ON treatment_events (document_id) WHERE document_id IS NOT NULL;

---- create above / drop below ----

DROP TABLE treatment_events;

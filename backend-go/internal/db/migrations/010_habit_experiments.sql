CREATE TABLE habit_experiments (
	id serial PRIMARY KEY,
	user_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	plan jsonb NOT NULL,
	entries jsonb NOT NULL DEFAULT '{}',
	stopped_on date,
	decision text CHECK (decision IN ('keep', 'drop', 'repeat')),
	version integer NOT NULL DEFAULT 1
);

CREATE INDEX habit_experiments_user_id_idx ON habit_experiments (user_id, id DESC);

---- create above / drop below ----

DROP TABLE habit_experiments;

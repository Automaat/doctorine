CREATE TABLE home_assistant (
    owner_id integer PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    config_id text NOT NULL,
    timezone text NOT NULL,
    initial_room text NOT NULL,
    connected boolean NOT NULL
);

CREATE TABLE home_assistant_rooms (
    owner_id integer NOT NULL REFERENCES home_assistant ON DELETE CASCADE,
    effective_on date NOT NULL,
    room_id text NOT NULL,
    PRIMARY KEY (owner_id, effective_on)
);

---- create above / drop below ----

DROP TABLE home_assistant_rooms, home_assistant;

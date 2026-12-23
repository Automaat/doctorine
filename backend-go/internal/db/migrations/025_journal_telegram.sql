CREATE TABLE journal_telegram (
    owner_id integer PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    binding bytea NOT NULL,
    status text NOT NULL CHECK (status IN ('disconnected', 'pending', 'paired', 'conflict')),
    prompt text NOT NULL,
    message_id bigint NOT NULL,
    expires_at timestamptz NOT NULL,
    rated boolean NOT NULL,
    next_update bigint NOT NULL,
    last_update_at timestamptz NOT NULL DEFAULT now(),
    pending_ack text NOT NULL DEFAULT '',
    ack_until timestamptz NOT NULL DEFAULT now(),
    retry_at timestamptz NOT NULL,
    next_send timestamptz NOT NULL
);

---- create above / drop below ----

DROP TABLE journal_telegram;

CREATE TABLE telegram_preferences (
    user_id integer PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    chat_id bigint NOT NULL UNIQUE CHECK (chat_id > 0),
    verified_at timestamptz NOT NULL DEFAULT now(),
    mute_dates boolean NOT NULL DEFAULT false,
    mute_recap boolean NOT NULL DEFAULT false,
    snooze_until date
);

-- The outbox doubles as the delivery log. Preserve the daily key on opt-out.
CREATE TABLE telegram_deliveries (
    user_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    local_day date NOT NULL,
    state text NOT NULL CHECK (state IN ('pending', 'uncertain', 'sent', 'canceled')),
    cycles jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, local_day),
    CHECK ((state = 'pending') = (cycles IS NOT NULL))
);

---- create above / drop below ----

DROP TABLE telegram_deliveries;
DROP TABLE telegram_preferences;

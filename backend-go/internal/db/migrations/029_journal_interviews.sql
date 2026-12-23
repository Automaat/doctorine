ALTER TABLE journal_telegram
    ADD COLUMN schedule jsonb NOT NULL DEFAULT '{}',
    ADD COLUMN schedule_revision bigint NOT NULL DEFAULT 0,
    ADD COLUMN progress jsonb NOT NULL DEFAULT '{}';

---- create above / drop below ----

-- Older consumers interpret every paired prompt as an energy menu.
UPDATE journal_telegram SET prompt='', message_id=0, rated=false, expires_at='epoch'
 WHERE status='paired';

ALTER TABLE journal_telegram
    DROP COLUMN progress,
    DROP COLUMN schedule_revision,
    DROP COLUMN schedule;

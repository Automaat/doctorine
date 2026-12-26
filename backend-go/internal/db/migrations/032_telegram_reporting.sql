ALTER TABLE source_consents
    ADD COLUMN report_history text,
    ADD CONSTRAINT reporting_history_choice CHECK (
        CASE WHEN source='telegram' AND purpose='reporting' AND granted
            THEN report_history IS NOT NULL AND report_history IN ('new','all')
            ELSE report_history IS NULL END
    );

ALTER TABLE journal_entries
    ADD COLUMN telegram_context text CHECK (telegram_context IN ('morning','daytime','evening','menu')),
    ADD COLUMN telegram_received_at text,
    ADD COLUMN report_revision integer CHECK (report_revision > 0);

---- create above / drop below ----

DELETE FROM source_consents WHERE source='telegram' AND purpose='reporting';
ALTER TABLE source_consents DROP COLUMN report_history;
ALTER TABLE journal_entries
    DROP COLUMN report_revision,
    DROP COLUMN telegram_received_at,
    DROP COLUMN telegram_context;

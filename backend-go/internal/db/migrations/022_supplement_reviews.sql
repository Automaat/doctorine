ALTER TABLE test_orders
    ADD COLUMN supplement_id integer,
    ADD COLUMN supplement_revision integer,
    ADD COLUMN supplement_zone text,
    ADD COLUMN supplement_digest boolean NOT NULL DEFAULT false,
    ADD FOREIGN KEY (owner_id,supplement_id,supplement_revision)
        REFERENCES supplement_revisions(owner_id,supplement_id,revision) ON DELETE CASCADE,
    ADD CHECK (
        (supplement_id IS NULL AND supplement_revision IS NULL AND supplement_zone IS NULL AND NOT supplement_digest)
        OR (supplement_id IS NOT NULL AND supplement_revision IS NOT NULL AND supplement_zone IS NOT NULL
            AND due_on IS NOT NULL AND NOT manual_only AND cadence_months = 0)
    );

CREATE INDEX supplement_reviews ON test_orders(owner_id,supplement_id,id)
    WHERE supplement_id IS NOT NULL;

-- Match Supplement.On even when a correction moves a future transition.
-- An older cycle reopened by evidence deletion cannot displace a newer decision.
CREATE FUNCTION current_review(o test_orders) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT o.supplement_id IS NULL OR (
        o.supplement_revision = (
            SELECT v.revision FROM supplement_revisions v
            WHERE v.owner_id=o.owner_id AND v.supplement_id=o.supplement_id
              AND v.effective_on <= (now() AT TIME ZONE o.supplement_zone)::date
              AND NOT EXISTS (
                  SELECT FROM supplement_revisions c
                  WHERE c.owner_id=v.owner_id AND c.supplement_id=v.supplement_id
                    AND c.revision=v.revision+1 AND c.correction
              )
            ORDER BY v.revision DESC LIMIT 1
        ) AND NOT EXISTS (
            SELECT FROM test_orders n
            WHERE n.owner_id=o.owner_id AND n.supplement_id=o.supplement_id AND n.id>o.id
        )
    )
$$;

---- create above / drop below ----

DROP FUNCTION current_review(test_orders);
DROP INDEX supplement_reviews;
ALTER TABLE test_orders DROP COLUMN supplement_digest, DROP COLUMN supplement_zone,
    DROP COLUMN supplement_revision, DROP COLUMN supplement_id;

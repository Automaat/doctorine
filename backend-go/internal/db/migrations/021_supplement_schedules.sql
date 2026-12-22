CREATE TABLE supplement_revisions (
    owner_id integer NOT NULL,
    supplement_id integer NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    correction boolean NOT NULL DEFAULT false CHECK (NOT correction OR revision > 1),
    effective_on date NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    action text NOT NULL CHECK (action IN ('start','change','pause','resume','stop','restart')),
    plan jsonb,
    PRIMARY KEY (owner_id, supplement_id, revision),
    FOREIGN KEY (owner_id, supplement_id) REFERENCES supplements(owner_id, id) ON DELETE CASCADE,
    CHECK ((action IN ('pause','stop')) = (plan IS NULL))
);

CREATE TABLE supplement_evidence (
    owner_id integer NOT NULL,
    supplement_id integer NOT NULL,
    revision integer NOT NULL,
    result_id integer NOT NULL,
    PRIMARY KEY (owner_id, supplement_id, revision, result_id),
    FOREIGN KEY (owner_id, supplement_id, revision)
        REFERENCES supplement_revisions(owner_id, supplement_id, revision) ON DELETE CASCADE,
    FOREIGN KEY (owner_id, result_id)
        REFERENCES examination_results(owner_id, id) ON DELETE CASCADE
);

CREATE INDEX supplement_evidence_result ON supplement_evidence(owner_id, result_id);

---- create above / drop below ----

DROP TABLE supplement_evidence;
DROP TABLE supplement_revisions;

ALTER TABLE examination_results
	ADD COLUMN source_document_id integer REFERENCES documents(id) ON DELETE SET NULL,
	ADD COLUMN source_sha256 char(64),
	ADD COLUMN source_reference varchar(120),
	ADD COLUMN source_page integer CHECK (source_page > 0),
	ADD COLUMN source_exam_date date,
	ADD CONSTRAINT result_source_complete CHECK (
		(source_sha256 IS NOT NULL AND source_page IS NOT NULL AND source_exam_date IS NOT NULL)
		OR (source_document_id IS NULL AND source_sha256 IS NULL AND source_page IS NULL AND source_exam_date IS NULL)
	),
	ADD CONSTRAINT unique_report_result UNIQUE (source_sha256, source_page, source_exam_date, test_key);

---- create above / drop below ----

ALTER TABLE examination_results
	DROP COLUMN source_document_id,
	DROP COLUMN source_sha256,
	DROP COLUMN source_reference,
	DROP COLUMN source_exam_date,
	DROP COLUMN source_page;

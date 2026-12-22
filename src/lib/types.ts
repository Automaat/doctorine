export interface DocumentRecord {
	id: number;
	title: string;
	document_type: string;
	issued_at: string | null;
	original_filename: string;
	content_type: string;
	size_bytes: number;
	sha256_hex: string;
	notes: string | null;
	illness_id: number | null;
	illness_title: string | null;
	examination_id: number | null;
	examination_title: string | null;
	created_at: string;
}

export interface Illness {
	id: number;
	title: string;
	status: 'active' | 'monitoring' | 'resolved';
	diagnosed_on: string | null;
	resolved_on: string | null;
	clinician: string | null;
	notes: string | null;
	created_at: string;
	updated_at: string;
}

export interface TreatmentEvent {
	id: number;
	revision: number;
	name: string;
	kind: 'start' | 'change' | 'stop';
	effective_on: string | null;
	instructions: string;
	document_id: number | null;
	recorded_at: string;
}

export interface Supplement {
	history: import('./supplements').Revision[];
	id: number;
	name: string;
	value: string;
	frequency: string;
	notes: string | null;
	created_at: string;
	updated_at: string;
}

export interface WeightEntry {
	id: number;
	measured_on: string;
	weight_kg: number;
	notes: string | null;
	created_at: string;
	updated_at: string;
}

export interface Examination {
	id: number;
	title: string;
	exam_date: string;
	category: string;
	facility: string | null;
	result_status: 'unknown' | 'normal' | 'attention' | 'urgent';
	summary: string | null;
	notes: string | null;
	results: ExaminationResult[];
	created_at: string;
	updated_at: string;
}

export interface ExaminationResult {
	source_document_id?: number;
	source_sha256?: string;
	source_reference?: string;
	source_page?: number;
	id: number;
	examination_id: number;
	definition_id: number | null;
	definition: ResultDefinition | null;
	test_key: string;
	name: string;
	value_text: string | null;
	value_numeric: number | null;
	value_prefix: '<' | '>' | '<=' | '>=' | null;
	unit: string | null;
	reference_min: number | null;
	reference_max: number | null;
	flag: string | null;
	display_order: number;
	created_at: string;
	updated_at: string;
}

export interface ResultDefinition {
	id: number;
	test_key: string;
	name: string;
	unit: string | null;
	reference_min: number | null;
	reference_max: number | null;
	category: string;
	created_at: string;
	updated_at: string;
}

export type TestOrderStatus = 'requested' | 'completed' | 'canceled';

export interface TestOrder {
	supplement_id?: number;
	supplement_revision?: number;
	supplement_digest?: boolean;
	requirements: string[][];
	cadence_months: number;
	manual_only: boolean;
	preparation: string;
	date_source: string;
	revision: number;
	previous_id: number | null;
	completed_on: string | null;
	evidence_ids: number[];
	today: string;
	candidates: { id: number; date: string; keys: string[] }[];
	id: number;
	source: string;
	test_keys: string[];
	reason: string | null;
	status: TestOrderStatus;
	requested_on: string;
	due_on: string | null;
	examination_id: number | null;
	notes: string | null;
	created_at: string;
	updated_at: string;
}

export type TokenScope = 'full' | 'read';

export interface PersonalToken {
	id: number;
	name: string;
	scope: TokenScope;
	expires_at: string | null;
	last_used_at: string | null;
	created_at: string;
}

export interface CreatedToken extends PersonalToken {
	token: string;
}

export interface Overview {
	document_count: number;
	illness_count: number;
	examination_count: number;
	flagged_results: number;
	recent_documents: DocumentRecord[];
}

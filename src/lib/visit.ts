import type { ExaminationResult, TestOrder, TreatmentEvent } from './types';
import type { PressureHistory } from './pressure';

type Result = Pick<
	ExaminationResult,
	| 'id'
	| 'examination_id'
	| 'name'
	| 'test_key'
	| 'value_text'
	| 'value_numeric'
	| 'value_prefix'
	| 'unit'
	| 'reference_min'
	| 'reference_max'
	| 'source_reference'
	| 'source_document_id'
	| 'source_page'
> & { exam_date: string; source_hash: string | null };

export interface VisitData {
	results: Result[];
	orders: Pick<TestOrder, 'id' | 'revision' | 'reason' | 'requirements' | 'due_on'>[];
	events: TreatmentEvent[];
	pressure: PressureHistory['summary'] | null;
}

export interface Section {
	id: string;
	title: string;
	rows: { id: string; text: string }[];
}

export function visitDate(iso: string) {
	return iso.split('-').reverse().join('.');
}

function decimal(n: number) {
	return String(n).replace('.', ',');
}

function range(r: Result) {
	if (r.source_reference) return r.source_reference;
	const { reference_min: min, reference_max: max } = r;
	if (min !== null && max !== null) return decimal(min) + '–' + decimal(max);
	if (min !== null) return '≥ ' + decimal(min);
	if (max !== null) return '≤ ' + decimal(max);
	return 'brak';
}

function value(r: Result) {
	return r.value_text?.trim() || (r.value_prefix ?? '') + decimal(r.value_numeric!);
}

function resultRow(r: Result) {
	const pdf = r.source_document_id
		? 'PDF #' + r.source_document_id
		: 'usunięty PDF ' + r.source_hash;
	const source =
		'bad. #' + r.examination_id + (r.source_page ? ', ' + pdf + ', s. ' + r.source_page : '');
	return {
		id: 'result-' + r.id,
		text: [
			visitDate(r.exam_date),
			r.name + ' ' + value(r) + (r.unit ? ' ' + r.unit : ''),
			'zakres: ' + range(r),
			source
		].join(' · ')
	};
}

function changes(results: Result[]) {
	const series = new Map<string, Result[]>();
	for (const r of results) {
		if (!r.unit || r.value_numeric === null || r.value_prefix) continue;
		const key = r.test_key + '|' + r.unit;
		const rows = series.get(key) ?? [];
		rows.push(r);
		series.set(key, rows);
	}
	const rows: Section['rows'] = [];
	for (const group of series.values()) {
		const newest = group[0],
			oldest = group[group.length - 1];
		if (newest.exam_date === oldest.exam_date || newest.value_numeric === oldest.value_numeric)
			continue;
		const point = (r: Result) =>
			value(r) + ' (' + visitDate(r.exam_date) + ', #' + r.examination_id + ')';
		rows.push({
			id: 'change-' + oldest.id + '-' + newest.id,
			text: newest.name + ' · ' + point(oldest) + ' → ' + point(newest) + ' ' + newest.unit
		});
	}
	return rows;
}

const kinds = { start: 'Rozpoczęcie', change: 'Zmiana', stop: 'Zakończenie' };

export function visitSections(data: VisitData, excluded: Set<string>): Section[] {
	const results = data.results.filter((r) => r.value_numeric !== null || r.value_text?.trim());
	const selected = excluded.has('results')
		? []
		: results.filter((r) => !excluded.has('result-' + r.id));
	const sections: Section[] = [
		{ id: 'results', title: 'Potwierdzone wyniki', rows: results.map(resultRow) },
		{ id: 'changes', title: 'Zmiany w wybranych wynikach', rows: changes(selected) },
		{
			id: 'events',
			title: 'Przebieg leczenia',
			rows: data.events.map((e) => ({
				id: 'event-' + e.id,
				text: [
					visitDate(e.effective_on!),
					kinds[e.kind],
					e.name,
					e.instructions,
					'#' + e.id + ' v' + e.revision,
					e.document_id ? 'PDF #' + e.document_id : ''
				]
					.filter(Boolean)
					.join(' · ')
			}))
		},
		{
			id: 'orders',
			title: 'Otwarte zlecenia (wszystkie terminy)',
			rows: data.orders.map((o) => ({
				id: 'order-' + o.id,
				text: [
					o.due_on ? 'Do ' + visitDate(o.due_on) : 'Bez terminu',
					o.reason,
					o.requirements.map((g) => g.join(' lub ')).join(', '),
					'#' + o.id + ' v' + o.revision
				]
					.filter(Boolean)
					.join(' · ')
			}))
		}
	];
	const p = data.pressure;
	if (p)
		sections.push({
			id: 'pressure',
			title: 'Ciśnienie tętnicze',
			rows: [
				{
					id: 'pairs',
					text: [
						p.count
							? 'Średnia: ' +
								decimal(p.mean_systolic!) +
								' / ' +
								decimal(p.mean_diastolic!) +
								' mmHg'
							: 'Brak pełnych par',
						'Liczba pomiarów: ' + p.count,
						'Dni z pomiarem: ' + p.days + ' z ' + p.period_days
					].join(' · ')
				}
			]
		});
	return sections;
}

export function selectedSections(sections: Section[], excluded: Set<string>, questions: string[]) {
	const chosen = sections
		.filter((s) => !excluded.has(s.id))
		.map((s) => ({ ...s, rows: s.rows.filter((row) => !excluded.has(row.id)) }));
	const rows = questions
		.map((q) => q.trim())
		.filter(Boolean)
		.map((text, i) => ({ id: 'question-' + i, text: i + 1 + '. ' + text }));
	if (rows.length > 3) throw new Error('Choose at most three questions.');
	return [{ id: 'questions', title: 'Pytania do lekarza', rows }, ...chosen].filter(
		(s) => s.rows.length
	);
}

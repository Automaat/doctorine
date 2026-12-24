import { formatDate, formatNumber, formatRange } from './format';
import { count, tr } from './i18n';
import type { PressureHistory } from './pressure';
import { requirementLabel } from './testOrders';
import type { ExaminationResult, TestOrder, TreatmentEvent } from './types';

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

export interface Row {
	id: string;
	/** The line printed in the PDF, which is always Polish. */
	text: string;
	/** The same record on screen, in the reader's language and without record numbers. */
	label?: string;
	note?: string;
}

export interface Section {
	id: string;
	/** The heading printed in the PDF. On screen a section is named by `sectionName`. */
	title: string;
	rows: Row[];
}

/** Names a section on screen, in the reader's language. */
export function sectionName(id: string): string {
	const names: Record<string, string> = {
		results: tr('Wyniki badań', 'Lab results'),
		changes: tr('Zmiany w wynikach', 'Changes in results'),
		events: tr('Historia leczenia', 'Treatment history'),
		orders: tr('Zaplanowane badania', 'Planned tests'),
		pressure: tr('Ciśnienie', 'Blood pressure')
	};
	return names[id] ?? id;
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

function shown(r: Result) {
	const number = (r.value_prefix ?? '') + formatNumber(r.value_numeric ?? 0);
	return (r.value_text?.trim() || number) + (r.unit ? ' ' + r.unit : '');
}

function shownRange({ source_reference, reference_min: min, reference_max: max }: Result) {
	const norm = tr('norma', 'range');
	if (source_reference) return `${norm} ${source_reference}`;
	if (min !== null && max !== null) return `${norm} ${formatNumber(min)}–${formatNumber(max)}`;
	if (min !== null) return `${norm} ≥ ${formatNumber(min)}`;
	if (max !== null) return `${norm} ≤ ${formatNumber(max)}`;
	return tr('bez normy', 'no range');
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
		].join(' · '),
		label: `${r.name} ${shown(r)}`,
		note: `${formatDate(r.exam_date)}, ${shownRange(r)}`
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
	const rows: Row[] = [];
	for (const group of series.values()) {
		const newest = group[0],
			oldest = group[group.length - 1];
		if (newest.exam_date === oldest.exam_date || newest.value_numeric === oldest.value_numeric)
			continue;
		const point = (r: Result) =>
			value(r) + ' (' + visitDate(r.exam_date) + ', #' + r.examination_id + ')';
		rows.push({
			id: 'change-' + oldest.id + '-' + newest.id,
			text: newest.name + ' · ' + point(oldest) + ' → ' + point(newest) + ' ' + newest.unit,
			label: `${newest.name}: ${formatNumber(oldest.value_numeric ?? 0)} → ${shown(newest)}`,
			note: formatRange(oldest.exam_date, newest.exam_date)
		});
	}
	return rows;
}

const kinds = { start: 'Rozpoczęcie', change: 'Zmiana', stop: 'Zakończenie' };

function kindName(kind: TreatmentEvent['kind']): string {
	return {
		start: tr('Rozpoczęcie', 'Start'),
		change: tr('Zmiana', 'Change'),
		stop: tr('Zakończenie', 'Stop')
	}[kind];
}

export function visitSections(data: VisitData, excluded: Set<string>): Section[] {
	const results = data.results.filter((r) => r.value_numeric !== null || r.value_text?.trim());
	const selected = excluded.has('results')
		? []
		: results.filter((r) => !excluded.has('result-' + r.id));
	const names = Object.fromEntries(data.results.map((r) => [r.test_key, r.name]));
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
					.join(' · '),
				label: `${kindName(e.kind)}: ${e.name}`,
				note: [formatDate(e.effective_on), e.instructions].filter(Boolean).join(', ')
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
					.join(' · '),
				label: o.reason || requirementLabel(o.requirements, names),
				note: o.due_on
					? `${tr('termin', 'due')} ${formatDate(o.due_on)}`
					: tr('bez terminu', 'no date')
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
					].join(' · '),
					label: p.count
						? `${tr('Średnia', 'Average')} ${formatNumber(p.mean_systolic!)} / ${formatNumber(p.mean_diastolic!)} mmHg`
						: tr('Brak pełnych pomiarów', 'No complete readings'),
					note: `${count(p.count, ['pomiar', 'pomiary', 'pomiarów'], ['reading', 'readings'])}, ${tr('dni z pomiarem', 'days with a reading')}: ${p.days} ${tr('z', 'of')} ${p.period_days}`
				}
			]
		});
	return sections;
}

export function selectedSections(
	sections: Section[],
	excluded: Set<string>,
	questions: string[]
): Section[] {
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

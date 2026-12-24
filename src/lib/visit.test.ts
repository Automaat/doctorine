import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';
import { PageSizes, PDFDocument } from 'pdf-lib';
import { sectionName, visitSections, selectedSections, type VisitData } from './visit';
import { visitPdf } from './visitPdf';

const font = new Uint8Array(readFileSync('node_modules/dejavu-fonts-ttf/ttf/DejaVuSans.ttf'));
const from = '2026-03-01',
	to = '2026-03-31';
const result: VisitData['results'][number] = {
	id: 1,
	examination_id: 7,
	exam_date: from,
	name: 'Żelazo',
	test_key: 'zelazo',
	value_numeric: 0,
	value_prefix: null,
	value_text: null,
	unit: 'µg/dl',
	reference_min: 0,
	reference_max: 12.25,
	source_hash: null
};
const records: VisitData = {
	results: [
		{
			...result,
			id: 2,
			examination_id: 8,
			exam_date: to,
			value_numeric: 15.5,
			value_text: '15,50',
			source_document_id: 9,
			source_page: 3,
			source_reference: '<16'
		},
		result,
		{ ...result, id: 3, value_numeric: null, value_text: ' ', name: 'excluded' }
	],
	events: [
		{
			id: 1,
			revision: 2,
			effective_on: to,
			recorded_at: '',
			kind: 'change',
			name: 'Przykład',
			instructions: 'Po posiłku',
			document_id: 4
		}
	],
	orders: [
		{
			id: 4,
			revision: 1,
			reason: 'Kontrola',
			requirements: [['crp', 'crp_ilosciowo']],
			due_on: null
		}
	],
	pressure: { count: 3, days: 2, period_days: 31, mean_systolic: 120.3, mean_diastolic: 70 }
};
function choose(ids: string[] = [], questions: string[] = []) {
	const excluded = new Set(ids);
	return selectedSections(visitSections(records, excluded), excluded, questions);
}

it('keeps dated values, ranges, sources, current events, alternatives and pair counts', () => {
	const sections = choose();
	const text = sections.flatMap((s) => s.rows.map((r) => r.text)).join('\n');
	expect(text).toContain('31.03.2026 · Żelazo 15,50 µg/dl · zakres: <16 · bad. #8, PDF #9, s. 3');
	expect(text).toContain('01.03.2026 · Żelazo 0 µg/dl · zakres: 0–12,25');
	expect(text).toContain('0 (01.03.2026, #7) → 15,50 (31.03.2026, #8)');
	expect(text).toContain('Zmiana · Przykład · Po posiłku · #1 v2 · PDF #4');
	expect(text).toContain('Bez terminu · Kontrola · crp lub crp_ilosciowo');
	expect(text).toContain('120,3 / 70 mmHg · Liczba pomiarów: 3 · Dni z pomiarem: 2 z 31');
	expect(text).not.toContain('excluded');
});

it('removes deselected data from changes and counts and accepts at most three questions', () => {
	const sections = choose(
		['result-2', 'orders', 'events', 'pressure'],
		['Jak często?', 'Kiedy?', 'Co zbadać?']
	);
	expect(sections.map((s) => s.id)).toEqual(['questions', 'results']);
	expect(sections[0].rows).toHaveLength(3);
	expect(sections[1].rows).toHaveLength(1);
	expect(JSON.stringify(sections)).not.toContain('15,50');
	expect(choose(['results']).some((s) => s.id === 'changes')).toBe(false);
	expect(() => choose([], ['a', 'b', 'c', 'd'])).toThrow('at most three');
});

it('does not compare different units or qualified measurements', () => {
	for (const patch of [{ unit: 'mg/dl' }, { value_prefix: '<' as const }]) {
		const data = { ...records, results: [records.results[0], { ...result, ...patch }] };
		expect(visitSections(data, new Set()).find((s) => s.id === 'changes')?.rows).toEqual([]);
	}
});

it.each([
	{ kind: 'empty', sections: [] },
	{ kind: 'populated', sections: choose([], ['Zażółć gęślą jaźń?']) }
])('makes a single A4 page for a $kind Polish summary', async ({ sections }) => {
	const pdf = await PDFDocument.load(await visitPdf(from, to, sections, font));
	expect(pdf.getPageCount()).toBe(1);
	expect(pdf.getPage(0).getSize()).toEqual({ width: PageSizes.A4[0], height: PageSizes.A4[1] });
});

it('blocks dense histories, overlong words and missing glyphs instead of clipping', async () => {
	const rows = Array.from({ length: 50 }, () => ({ id: 'test', text: 'Próba' }));
	await expect(
		visitPdf(from, to, [{ id: 'results', title: 'Wyniki', rows }], font)
	).rejects.toThrow('exceeds one A4');
	await expect(visitPdf(from, to, choose([], ['x'.repeat(200)]), font)).rejects.toThrow('wider');
	await expect(visitPdf(from, to, choose([], ['🧪']), font)).rejects.toThrow('character');
});

it('names records on screen in the reader’s language while the PDF text stays Polish', () => {
	const label = (id: string) => {
		const section = choose().find((s) => s.id === id)!;
		return [sectionName(id), section.title, section.rows[0].label, section.rows[0].note];
	};
	expect(label('results')).toEqual([
		'Lab results',
		'Potwierdzone wyniki',
		'Żelazo 15,50 µg/dl',
		'31 Mar 2026, range <16'
	]);
	expect(label('changes').slice(2)).toEqual(['Żelazo: 0 → 15,50 µg/dl', '1 Mar – 31 Mar 2026']);
	expect(label('events').slice(2)).toEqual(['Change: Przykład', '31 Mar 2026, Po posiłku']);
	expect(label('orders').slice(2)).toEqual(['Kontrola', 'no date']);
	const english = choose().map((s) => s.rows.map((r) => r.text));
	document.documentElement.lang = 'pl';
	expect(label('pressure').slice(2)).toEqual([
		'Średnia 120,3 / 70 mmHg',
		'3 pomiary, dni z pomiarem: 2 z 31'
	]);
	expect(choose().map((s) => s.rows.map((r) => r.text))).toEqual(english);
});

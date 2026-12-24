import { describe, expect, it } from 'vitest';
import type { Examination, ExaminationResult } from '$lib/types';
import {
	byYear,
	categoryName,
	coverage,
	examName,
	examOption,
	flagged,
	ownTitle,
	readingOrder,
	sources
} from './exam';

function result(test_key: string, over: Partial<ExaminationResult> = {}): ExaminationResult {
	return {
		id: 1,
		examination_id: 1,
		definition_id: null,
		definition: null,
		test_key,
		name: test_key.toUpperCase(),
		value_text: '5',
		value_numeric: 5,
		value_prefix: null,
		unit: null,
		reference_min: 1,
		reference_max: 10,
		flag: null,
		display_order: 1,
		created_at: '',
		updated_at: '',
		...over
	};
}

function exam(over: Partial<Examination> = {}): Examination {
	return {
		id: 1,
		title: 'Wyniki laboratoryjne 2026-08-10',
		exam_date: '2026-08-10',
		category: 'laboratory',
		facility: null,
		result_status: 'unknown',
		summary: null,
		notes: null,
		results: [],
		created_at: '',
		updated_at: '',
		...over
	};
}

describe('exam names', () => {
	it.each([
		['Wyniki laboratoryjne 2026-08-10', null],
		['Badania laboratoryjne 10.08.2026', null],
		['Laboratory report', null],
		['Badanie laboratoryjne 12345678', null],
		['Badania laboratoryjne nr 12345678', null],
		['USG tarczycy 12345678', 'USG tarczycy 12345678'],
		['USG tarczycy, 2026-08-10', 'USG tarczycy'],
		['Kontrola 2025-01-01', 'Kontrola 2025-01-01']
	])('keeps only what %s adds', (title, own) => {
		expect(ownTitle(exam({ title }))).toBe(own);
	});

	it('falls back to the date', () => {
		expect(examName(exam())).toBe('Results from 10 Aug 2026');
		expect(examName(exam({ title: 'MRI' }))).toBe('MRI');
		expect(examOption(exam({ results: [result('tsh')] }))).toBe('10 Aug 2026 · 1 result');
		document.documentElement.lang = 'pl';
		expect(examName(exam())).toBe('Wyniki z 10 sie 2026');
	});

	it('hides the kind every exam gets by default and keeps a typed one', () => {
		expect(categoryName('general')).toBeNull();
		expect(categoryName('laboratory')).toBe('Lab work');
		expect(categoryName('kardiologia')).toBe('kardiologia');
	});
});

describe('exam contents', () => {
	it('names a few markers and summarises many by group', () => {
		expect(coverage({ results: [result('tsh'), result('crp')] })).toBe('TSH, CRP');
		const many = ['tsh', 'crp', 'alt', 'glukoza', 'kreatynina', 'hemoglobina'].map((key) =>
			result(key)
		);
		expect(coverage({ results: many.slice(0, 4) })).toBe('Thyroid, Glucose, Liver, Inflammation');
		expect(coverage({ results: many })).toBe('Blood count, Thyroid, Glucose and 3 more');
		document.documentElement.lang = 'pl';
		expect(coverage({ results: many })).toBe(
			'Morfologia krwi, Tarczyca, Gospodarka cukrowa i 3 inne'
		);
	});

	it('orders exams from the newest, by year', () => {
		const years = byYear([
			exam({ id: 1, exam_date: '2024-05-01' }),
			exam({ id: 2, exam_date: '2026-01-01' }),
			exam({ id: 3, exam_date: '2024-09-03' }),
			exam({ id: 4, exam_date: '2024-09-03' })
		]);
		expect(years.map(({ year, items }) => [year, items.map(({ id }) => id)])).toEqual([
			['2026', [2]],
			['2024', [4, 3, 1]]
		]);
	});

	it('puts results out of range first and never repeats them in their group', () => {
		const results = [
			result('tsh', { id: 1, value_numeric: 11 }),
			result('ft4', { id: 2, display_order: 3 }),
			result('ft3', { id: 3, display_order: 2 }),
			result('crp', { id: 4, value_numeric: 0.5 })
		];
		const order = readingOrder({ results });
		expect(order.outside.map((item) => [item.result.test_key, item.flag])).toEqual([
			['tsh', 'H'],
			['crp', 'L']
		]);
		expect(order.groups).toHaveLength(1);
		expect(order.groups[0].items.map((item) => item.result.test_key)).toEqual(['ft3', 'ft4']);
		expect(flagged({ results })).toBe(2);
	});

	it('trusts the flag a reviewed PDF row was saved with, even without one', () => {
		const read = result('tsh', { value_numeric: 11, source_page: 1, source_document_id: 4 });
		expect(readingOrder({ results: [read] }).outside).toEqual([]);
	});

	it('cites each PDF page and keeps the digest of a removed file', () => {
		const sha = 'abcdef1234567890';
		const results = [
			result('tsh', { source_page: 2, source_document_id: 4, source_sha256: sha }),
			result('crp', { source_page: 1, source_sha256: sha }),
			result('ft4', { source_page: 2, source_document_id: 4, source_sha256: sha }),
			result('alt')
		];
		expect(sources({ results })).toEqual([
			{ documentId: null, digest: 'abcdef1234', page: 1, names: ['CRP'] },
			{ documentId: 4, digest: 'abcdef1234', page: 2, names: ['TSH', 'FT4'] }
		]);
	});
});

import { describe, expect, it } from 'vitest';
import {
	buildMarkers,
	change,
	markerFlag,
	markerGroup,
	outOfRange,
	rangeText,
	resultText
} from './markers';
import type { Examination, ExaminationResult } from './types';

function makeResult(overrides: Partial<ExaminationResult> = {}): ExaminationResult {
	return {
		id: 1,
		examination_id: 1,
		definition_id: null,
		definition: null,
		test_key: 'glukoza',
		name: 'Glukoza',
		value_text: null,
		value_numeric: null,
		value_prefix: null,
		unit: 'mg/dL',
		reference_min: null,
		reference_max: null,
		flag: null,
		display_order: 0,
		created_at: '',
		updated_at: '',
		...overrides
	};
}

function makeExam(
	id: number,
	exam_date: string,
	results: Partial<ExaminationResult>[]
): Examination {
	return {
		id,
		title: `Exam ${id}`,
		exam_date,
		category: 'laboratory',
		facility: null,
		result_status: 'unknown',
		summary: null,
		notes: null,
		results: results.map(makeResult),
		created_at: '',
		updated_at: ''
	};
}

describe('markerFlag', () => {
	it.each([
		['the lab flag wins over the range', { flag: 'H', value_numeric: 1, reference_max: 100 }, 'H'],
		['a lab flag in its own words is kept', { flag: '*', value_numeric: 1 }, 'X'],
		['text without a flag is not judged', { value_text: 'nieobecne' }, null],
		['below the minimum', { value_numeric: 3, reference_min: 4 }, 'L'],
		['above the maximum', { value_numeric: 11, reference_max: 10 }, 'H'],
		['on the minimum', { value_numeric: 4, reference_min: 4, reference_max: 10 }, null],
		['on the maximum', { value_numeric: 10, reference_min: 4, reference_max: 10 }, null],
		['"<=" at the minimum', { value_numeric: 4, reference_min: 4, value_prefix: '<=' }, 'L'],
		['">=" at the maximum', { value_numeric: 10, reference_max: 10, value_prefix: '>=' }, 'H'],
		[
			'a confirmed report keeps its own judgement',
			{ value_numeric: 11, reference_max: 10, source_page: 1 },
			null
		]
	] as [string, Partial<ExaminationResult>, string | null][])('%s', (_, result, flag) => {
		expect(markerFlag(makeResult(result))).toBe(flag);
	});
});

describe('buildMarkers', () => {
	const exams = [
		makeExam(1, '2025-01-01', [
			{ test_key: 'tsh', name: 'TSH', value_numeric: 9, reference_max: 4, unit: 'uIU/ml' },
			{ test_key: 'ferrytyna', name: 'Ferrytyna', value_numeric: 60, reference_min: 30 }
		]),
		makeExam(2, '2026-01-01', [
			{ test_key: 'tsh', name: 'TSH', value_numeric: 2, reference_max: 4, unit: 'uIU/ml' }
		]),
		makeExam(3, '2026-03-01', [
			{ test_key: 'ferrytyna', name: 'Ferrytyna', value_numeric: 22, reference_min: 30 }
		])
	];

	it('keeps every value, newest first, whatever order the exams arrive in', () => {
		const tsh = buildMarkers(exams).find(({ key }) => key === 'tsh');
		expect(tsh?.latest.examinationId).toBe(2);
		expect(tsh?.history.map(({ date }) => date)).toEqual(['2026-01-01', '2025-01-01']);
	});

	it('lists a marker as out of range only when its newest value is', () => {
		expect(outOfRange(buildMarkers(exams)).map(({ key }) => key)).toEqual(['ferrytyna']);
	});
});

describe('change', () => {
	it('compares only numbers in the same unit', () => {
		const [marker] = buildMarkers([
			makeExam(1, '2024-01-01', [{ value_numeric: 80 }]),
			makeExam(2, '2025-01-01', [{ value_numeric: 5, unit: 'mmol/l' }]),
			makeExam(3, '2026-01-01', [{ value_numeric: 92 }])
		]);
		expect(change(marker)).toBe(12);
	});

	it('stays empty for a first value or words', () => {
		const [first] = buildMarkers([makeExam(1, '2024-01-01', [{ value_numeric: 80 }])]);
		const [words] = buildMarkers([
			makeExam(1, '2024-01-01', [{ value_numeric: 80 }]),
			makeExam(2, '2025-01-01', [{ value_text: 'ślad' }])
		]);
		expect(change(first)).toBeNull();
		expect(change(words)).toBeNull();
	});
});

describe('texts', () => {
	it('prints one-sided and missing ranges', () => {
		expect(rangeText(makeResult({ reference_min: 30, reference_max: 400 }))).toBe('30–400');
		expect(rangeText(makeResult({ reference_max: 5 }))).toBe('≤ 5');
		expect(rangeText(makeResult({ reference_min: 40 }))).toBe('≥ 40');
		expect(rangeText(makeResult({ source_reference: 'ujemny' }))).toBe('ujemny');
		expect(rangeText(makeResult())).toBeNull();
	});

	it('prefers the value as the lab wrote it', () => {
		expect(resultText(makeResult({ value_text: '<5,0', value_numeric: 5 }))).toBe('<5,0');
		expect(resultText(makeResult({ value_prefix: '<', value_numeric: 5 }))).toBe('<5');
		expect(resultText(makeResult())).toBe('—');
	});
});

describe('markerGroup', () => {
	it.each([
		['tsh', 'thyroid'],
		['hemoglobina', 'blood'],
		['hemoglobina_glikowana', 'glucose'],
		['cholesterol_nie_hdl', 'lipids'],
		['alt', 'liver'],
		['egfr', 'kidney'],
		['witamina_d_25_oh', 'minerals'],
		['crp', 'inflammation'],
		['mocz_glukoza', 'urine'],
		['nieznany_wskaznik', 'other']
	])('%s belongs to %s', (key, group) => {
		expect(markerGroup(key)).toBe(group);
	});
});

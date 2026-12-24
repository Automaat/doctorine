import { describe, expect, it } from 'vitest';
import type { ResultDefinition } from '$lib/types';
import {
	buildResults,
	definitionHint,
	emptyDraft,
	matchingDefinitions,
	rename,
	unitOptions
} from './drafts';

function definition(id: number, test_key: string, name: string): ResultDefinition {
	return {
		id,
		test_key,
		name,
		unit: 'mg/dl',
		reference_min: null,
		reference_max: 190,
		category: 'laboratory',
		created_at: '',
		updated_at: ''
	};
}
const known = [definition(1, 'plytki_krwi', 'Płytki krwi'), definition(2, 'crp', 'CRP')];

describe('results typed by hand', () => {
	it.each([
		['<5,0', 5, '<'],
		['>= 12.5', 12.5, '>='],
		['44', 44, null],
		['ujemny', null, null]
	])('reads %s', (value, number, prefix) => {
		const [result] = buildResults([{ ...emptyDraft(1), name: 'Test', value }]);
		expect(result).toMatchObject({
			value_text: value,
			value_numeric: number,
			value_prefix: prefix
		});
	});

	it('skips empty rows, keeps the row order and refuses repeats', () => {
		const crp = { ...emptyDraft(2), name: 'CRP', value: '1' };
		expect(buildResults([emptyDraft(1), crp])).toMatchObject([
			{ test_key: 'crp', display_order: 2 }
		]);
		expect(() => buildResults([crp, { ...crp, id: 3 }])).toThrow('on the list twice');
		expect(() => buildResults([{ ...crp, value: '' }])).toThrow('a name and a value');
		expect(() => buildResults([{ ...crp, name: '???' }])).toThrow('letters or digits');
	});

	it('joins a marker typed by name or key and lets go of it when the text changes', () => {
		const draft = emptyDraft(1);
		rename(draft, 'plytki_krwi', known);
		expect(draft).toMatchObject({ definitionID: 1, name: 'Płytki krwi', unit: 'mg/dl' });
		rename(draft, 'Płytki krwi 2', known);
		expect(draft).toMatchObject({ definitionID: null, testKey: '', name: 'Płytki krwi 2' });
	});

	it('finds markers without Polish letters and offers their units', () => {
		expect(matchingDefinitions(known, 'plytki').map(({ id }) => id)).toEqual([1]);
		expect(matchingDefinitions(known, '')).toHaveLength(2);
		expect(definitionHint(known[0])).toBe('range ≤ 190 mg/dl');
		expect(unitOptions([{ ...known[0], unit: 'IU/ml' }])).toContain('IU/ml');
	});
});

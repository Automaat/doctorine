import { describe, expect, it } from 'vitest';
import {
	dueLabel,
	missing,
	nowQueue,
	parseRequirements,
	requirementLabel,
	suggestions,
	testKey,
	testName
} from './testOrders';
import type { TestOrder } from './types';

const order: TestOrder = {
	id: 1,
	source: 'coach',
	test_keys: ['a', 'b', 'c'],
	reason: null,
	status: 'requested',
	requested_on: '2026-06-01',
	due_on: null,
	examination_id: null,
	notes: null,
	created_at: '',
	updated_at: '',
	requirements: [['a'], ['b', 'c']],
	revision: 1,
	manual_only: false,
	cadence_months: 0,
	preparation: '',
	date_source: 'Order',
	previous_id: null,
	completed_on: null,
	evidence_ids: [],
	today: '2026-07-01',
	candidates: []
};

describe('follow-up plan', () => {
	it('uses the server calendar and never marks an undated order overdue', () => {
		expect(nowQueue(order)).toBe(false);
		expect(dueLabel(order)).toBe('No due date');
		expect(dueLabel({ ...order, due_on: order.today })).toBe('Due today');
		expect(dueLabel({ ...order, due_on: '2026-06-30' })).toContain('Overdue');
		expect(nowQueue({ ...order, due_on: '2026-07-02' })).toBe(false);
	});

	it('combines only selected documents, respecting alternatives', () => {
		const pending = {
			...order,
			candidates: [
				{ id: 1, date: order.today, keys: ['a'] },
				{ id: 2, date: order.today, keys: ['c'] }
			]
		};
		expect(nowQueue(pending)).toBe(true);
		expect(requirementLabel(missing(pending, [1]))).toBe('B or C');
		expect(missing(pending, [2])).toEqual([['a']]);
		expect(missing(pending, [1, 2])).toEqual([]);
	});

	it('keeps panels distinct from aliases', () => {
		const panel = suggestions().find(([name]) => name === 'Blood count');
		expect(parseRequirements(panel?.[1] ?? '')).toHaveLength(5);
		expect(parseRequirements('a, b | c')).toEqual(order.requirements);
	});

	it('names tests as saved results do and falls back to readable words', () => {
		const names = { witamina_d_25_oh: 'Witamina D 25(OH)' };
		expect(testName('witamina_d_25_oh', names)).toBe('Witamina D 25(OH)');
		expect(testName('tsh')).toBe('TSH');
		expect(testName('kwas_foliowy')).toBe('Kwas foliowy');
	});

	it('turns typed names into keys the server accepts', () => {
		const names = { witamina_d_25_oh: 'Witamina D 25(OH)' };
		expect(testKey('witamina d 25(oh)', names)).toBe('witamina_d_25_oh');
		expect(testKey('Płytki krwi')).toBe('plytki_krwi');
		expect(testKey('  Żelazo ')).toBe('zelazo');
		expect(testKey('***')).toBe('');
	});
});

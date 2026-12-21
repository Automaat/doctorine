import { describe, expect, it } from 'vitest';
import {
	dueLabel,
	missing,
	nowQueue,
	parseRequirements,
	requirementLabel,
	suggestions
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
		expect(dueLabel({ ...order, due_on: '2026-06-30' })).toContain('overdue');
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
		expect(requirementLabel(missing(pending, [1]))).toBe('b or c');
		expect(missing(pending, [2])).toEqual([['a']]);
		expect(missing(pending, [1, 2])).toEqual([]);
	});

	it('keeps panels distinct from aliases', () => {
		const panel = suggestions.find(([name]) => name === 'Blood count');
		expect(parseRequirements(panel?.[1] ?? '')).toHaveLength(5);
		expect(parseRequirements('a, b | c')).toEqual(order.requirements);
	});
});

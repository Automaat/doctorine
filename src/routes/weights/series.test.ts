import { describe, expect, it } from 'vitest';
import type { WeightEntry } from '$lib/types';
import type { Reading } from '../weekly/review';
import { weightSeries, within } from './series';

const typed = (measured_on: string, weight_kg: number) =>
	({ measured_on, weight_kg }) as WeightEntry;
const scale = (day: string, value: number, more: Partial<Reading> = {}) =>
	({ day, value, definition: 'body_mass', unit: 'kg', ...more }) as Reading;

describe('weightSeries', () => {
	it('puts typed and scale weights on one line, with the typed value winning its day', () => {
		expect(
			weightSeries(
				[typed('2026-06-21', 78), typed('2026-01-05', 82.4)],
				[scale('2026-12-23', 76.6), scale('2026-06-21', 79)]
			)
		).toEqual([
			{ date: '2026-01-05', value: 82.4 },
			{ date: '2026-06-21', value: 78 },
			{ date: '2026-12-23', value: 76.6 }
		]);
	});

	it('keeps the preferred source, which the server lists first, and skips other units', () => {
		expect(
			weightSeries(
				[],
				[
					scale('2026-12-23', 76.6),
					scale('2026-12-23', 77.9),
					scale('2026-12-22', 169, { unit: 'lb' })
				]
			)
		).toEqual([{ date: '2026-12-23', value: 76.6 }]);
	});
});

describe('within', () => {
	const points = ['2025-12-24', '2026-09-23', '2026-09-24', '2026-12-24'].map((date) => ({
		date,
		value: 1
	}));

	it('counts calendar months back from today', () => {
		expect(within(points, '2026-12-24', 3).map(({ date }) => date)).toEqual([
			'2026-09-24',
			'2026-12-24'
		]);
		expect(within(points, '2026-12-24', 12)).toHaveLength(4);
		expect(within(points, '2026-12-24', null)).toBe(points);
	});
});

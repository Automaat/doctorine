import { fromAbsolute, parseDate, toCalendarDate } from '@internationalized/date';
import { describe, expect, it } from 'vitest';
import { aligned, identity, localStamp, reviewDays, reviewSeries, type Reading } from './review';

const today = '2026-03-29';
const days = reviewDays(null, parseDate(today));
const weight: Reading = {
	metric: 'weight',
	definition: 'body_mass',
	unit: 'kg',
	day: today,
	source_id: 'band',
	profile: 'one',
	sample_id: 'x',
	priority: 10,
	revision: 1,
	quality: 'measured',
	value: 70,
	observed_at: '2026-03-28T23:10:00Z',
	timezone: 'Europe/Warsaw'
};

describe('review windows', () => {
	it('uses local calendar days through the spring transition and across year end', () => {
		const instant = Date.parse('2026-03-28T23:30:00Z');
		const date = (zone: string) => toCalendarDate(fromAbsolute(instant, zone));
		expect(reviewDays(null, date('Europe/Warsaw'))).toEqual(days);
		expect(reviewDays(null, date('America/New_York'))[13]).toBe('2026-03-28');
		expect(reviewDays('2026-01-01', parseDate(today))[0]).toBe('2025-12-19');
		expect(reviewDays('2026-02-30', parseDate(today))).toEqual(days);
		expect(reviewDays('2027-01-01', parseDate(today))).toEqual(days);
		expect(days[0]).toBe('2026-03-16');
	});
	it('distinguishes repeated local times and keeps date-only rows untimed', () => {
		const first = localStamp({ ...weight, observed_at: '2026-10-25T00:30:00Z' });
		const second = localStamp({ ...weight, observed_at: '2026-10-25T01:30:00Z' });
		expect(first).not.toBe(second);
		expect(localStamp({ ...weight, observed_at: null })).toBe('Date only');
	});
	it('pairs matching complete weekdays only and never fills gaps with zeros', () => {
		const steps = { ...weight, metric: 'steps', definition: 'daily_total', unit: 'count' };
		const rows = [
			[0, 100],
			[1, 200],
			[6, 500],
			[7, 0],
			[9, 400],
			[13, 300]
		].map(([i, value]) => ({ ...steps, day: days[i], value }));
		const series = reviewSeries(days, rows, [], [], {}, today);
		const movement = series.find((s) => s.metric === 'steps')!;
		expect(movement.change).toEqual({ count: 1, value: -100 });
		expect(movement.current).toEqual({ count: 2, value: 200 });
		expect(movement.prior).toEqual({ count: 2, value: 150 });
		expect(movement.points[8].value).toBeNull();
		expect(series[0].current).toEqual({ count: 0, value: null });
	});
	it.each([
		['steps', 'daily_total', 'count', 10000, 500],
		['session', 'training_duration', 'min', 45, 5]
	] as const)(
		'compares only complete days for %s but retains today in the records',
		(metric, definition, unit, total, partial) => {
			const rows = days.map((day, i) => ({
				...weight,
				day,
				metric,
				definition,
				unit,
				value: i === 13 ? partial : i === 6 ? total * 2 : total
			}));
			const summary = (now: string) =>
				reviewSeries(days, rows, [], [], {}, now).find((s) => s.metric === metric)!;
			const active = summary(today);
			expect(active.periodDays).toBe(6);
			expect(active.current).toEqual({ count: 6, value: total });
			expect(active.prior).toEqual(active.current);
			expect(active.change).toEqual({ count: 6, value: 0 });
			expect(active.points[13].value).toBe(partial);
			const finished = summary('2026-03-30');
			expect(finished.periodDays).toBe(7);
			expect(finished.current).toEqual({ count: 7, value: (6 * total + partial) / 7 });
			expect(finished.prior).toEqual({ count: 7, value: (8 * total) / 7 });
		}
	);
	it('uses one selected current revision by source, profile and sample', () => {
		const manual = { ...weight, observed_at: null, source_id: 'manual', priority: 0, value: 75 };
		const other = { ...weight, profile: 'two', value: 76, revision: 2 };
		const rows = [manual, weight, other];
		expect(reviewSeries(days, [manual], rows, [], {}, today)[0].current).toEqual({
			count: 1,
			value: 75
		});
		const choice = { [today]: identity(other) };
		expect(reviewSeries(days, [manual], rows, [], choice, today)[0].current.value).toBe(76);
		expect(reviewSeries(days, [manual], [manual], [], choice, today)[0].current.value).toBe(75);
	});
	it('sums training sessions by day and keeps incompatible recovery definitions separate', () => {
		const session = {
			...weight,
			day: days[12],
			metric: 'session',
			definition: 'training_duration',
			unit: 'min',
			value: 20
		};
		const hrv = { ...weight, metric: 'hrv', definition: 'rmssd', unit: 'ms', value: 31 };
		const rows = [
			session,
			{ ...session, value: 15 },
			hrv,
			{ ...hrv, definition: 'sdnn', value: 18 },
			{ ...hrv, definition: 'garmin_overnight_average', value: 45 },
			{ ...hrv, unit: 's', value: 0.03 }
		];
		const series = reviewSeries(days, rows, [], [], {}, today);
		expect(series.find((s) => s.metric === 'session')?.current).toEqual({ count: 1, value: 35 });
		expect(series.filter((s) => s.metric === 'hrv').map((s) => s.current.value)).toEqual([
			45, 31, 18
		]);
	});
	it('uses measured minutes from the matching wake-day sleep and rejects fallback or stale intervals', () => {
		const sleep = {
			...weight,
			metric: 'sleep',
			definition: 'total',
			unit: 'min',
			value: 400,
			observed_at: '2026-03-28T21:00:00Z',
			ended_at: '2026-03-29T05:00:00Z'
		};
		const nap = { ...sleep, observed_at: '2026-03-29T04:30:00Z', value: 28, sample_id: 'nap' };
		const night = {
			day: today,
			start: '2026-03-28T22:00:00+01:00',
			end: '2026-03-29T07:00:00+02:00',
			sleep_source_id: 'band',
			sleep_profile: 'one',
			sleep_sample_id: 'x',
			room_id: 'east',
			fallback: false,
			duration_seconds: 28800,
			covered_seconds: 600,
			average_ppm: 600,
			peak_ppm: 620
		};
		const rows = [nap, sleep, { ...sleep, priority: 20, source_id: 'second', value: 420 }];
		const series = reviewSeries(days, [], rows, [], {}, today);
		expect(series.find((s) => s.metric === 'sleep')?.current.value).toBe(400);
		const longer = {
			...sleep,
			sample_id: 'other',
			observed_at: '2026-03-28T20:00:00Z',
			value: 470
		};
		const selected = reviewSeries(days, [], [longer, sleep], [night], {}, today).find(
			(s) => s.metric === 'sleep'
		)!;
		expect(selected.points[13].rows).toEqual([sleep]);
		expect(selected.current.value).toBe(400);
		expect(aligned(sleep, night)).toBe(true);
		expect(aligned(sleep, { ...night, fallback: true })).toBe(false);
		expect(aligned(sleep, { ...night, sleep_profile: 'two' })).toBe(false);
		expect(aligned(sleep, { ...night, day: days[12] })).toBe(false);
		expect(aligned(sleep, { ...night, end: '2026-03-29T04:00:00Z' })).toBe(false);
	});
});

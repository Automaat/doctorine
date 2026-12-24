import { fromAbsolute, parseDate, toCalendarDate } from '@internationalized/date';
import { describe, expect, it } from 'vitest';
import {
	aligned,
	identity,
	localStamp,
	nearbyWeeks,
	reviewDays,
	reviewSeries,
	type Reading
} from './review';

const today = '2026-03-29';
const clock = { today, instant: Date.parse('2026-03-29T10:00:00Z') };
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
	it('steps week by week and stops at today and at the first supported date', () => {
		expect(nearbyWeeks(today, today)).toEqual({ previous: '/weekly?end=2026-03-22', next: null });
		expect(nearbyWeeks('2026-03-22', today).next).toBe('/weekly');
		expect(nearbyWeeks('2026-03-25', today).next).toBe('/weekly');
		expect(nearbyWeeks('2026-03-10', today).next).toBe('/weekly?end=2026-03-17');
		expect(nearbyWeeks('0001-01-20', today).previous).toBeNull();
		expect(nearbyWeeks('0001-01-21', today).previous).toBe('/weekly?end=0001-01-14');
	});
	it('distinguishes repeated local times and keeps date-only rows untimed', () => {
		const first = localStamp({ ...weight, observed_at: '2026-10-25T00:30:00Z' });
		const second = localStamp({ ...weight, observed_at: '2026-10-25T01:30:00Z' });
		expect(first).not.toBe(second);
		expect(localStamp({ ...weight, observed_at: null })).toBe('no time');
		expect(localStamp({ ...weight, timezone: 'Unknown/Zone' }, false)).toMatch(/^\d\d:\d\d$/);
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
		const series = reviewSeries(days, rows, [], [], {}, clock);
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
			const summary = (now: typeof clock) =>
				reviewSeries(days, rows, [], [], {}, now).find((s) => s.metric === metric)!;
			const active = summary(clock);
			expect(active.periodDays).toBe(6);
			expect(active.current).toEqual({ count: 6, value: total });
			expect(active.prior).toEqual(active.current);
			expect(active.change).toEqual({ count: 6, value: 0 });
			expect(active.points[13].value).toBe(partial);
			const ahead = { today: '2026-03-30', instant: Date.parse('2026-03-29T21:59:59Z') };
			const partialDeviceDay = summary(ahead);
			expect(partialDeviceDay.excludedDays).toEqual([today]);
			expect(partialDeviceDay.current).toEqual(active.current);
			expect(partialDeviceDay.prior).toEqual(active.prior);
			expect(partialDeviceDay.change).toEqual(active.change);
			const finished = summary({ ...ahead, instant: Date.parse('2026-03-29T22:00:00Z') });
			expect(finished.periodDays).toBe(7);
			expect(finished.current).toEqual({ count: 7, value: (6 * total + partial) / 7 });
			expect(finished.prior).toEqual({ count: 7, value: (8 * total) / 7 });
		}
	);
	it('excludes the whole training day when any session is still on its device date', () => {
		const session = {
			...weight,
			metric: 'session',
			definition: 'training_duration',
			unit: 'min',
			value: 20
		};
		const rows = [
			{ ...session, day: days[12], timezone: 'Unknown/Zone' },
			{ ...session, timezone: 'Pacific/Kiritimati' },
			session
		];
		const series = reviewSeries(
			days,
			rows,
			[],
			[],
			{},
			{
				today: '2026-03-30',
				instant: Date.parse('2026-03-29T11:00:00Z')
			}
		);
		const training = series.find((item) => item.metric === 'session')!;
		expect(training.points[13].value).toBe(40);
		expect(training.excludedDays).toEqual([today]);
		expect(training.current).toEqual({ count: 1, value: 20 });
	});
	it('uses the latest activity zone for missing days without carrying over old travel zones', () => {
		const steps = { ...weight, metric: 'steps', definition: 'daily_total', unit: 'count' };
		const warsaw = { ...steps, day: days[12], observed_at: '2026-03-28T15:00:00Z' };
		const travel = {
			...steps,
			day: days[6],
			timezone: 'Pacific/Honolulu',
			observed_at: '2026-03-22T21:00:00Z'
		};
		const summary = (at: string) =>
			reviewSeries(
				days,
				[warsaw, travel],
				[],
				[],
				{},
				{
					today: '2026-03-30',
					instant: Date.parse(at)
				}
			).find((item) => item.metric === 'steps')!;
		const open = summary('2026-03-29T11:00:00Z');
		expect(open.excludedDays).toEqual([today]);
		expect(open.prior.count).toBe(0);
		const closed = summary('2026-03-30T06:00:00Z');
		expect(closed.excludedDays).toEqual([]);
		expect(closed.prior.count).toBe(1);
	});
	it('uses one selected current revision by source, profile and sample', () => {
		const manual = { ...weight, observed_at: null, source_id: 'manual', priority: 0, value: 75 };
		const other = { ...weight, profile: 'two', value: 76, revision: 2 };
		const rows = [manual, weight, other];
		expect(reviewSeries(days, [manual], rows, [], {}, clock)[0].current).toEqual({
			count: 1,
			value: 75
		});
		const choice = { [today]: identity(other) };
		expect(reviewSeries(days, [manual], rows, [], choice, clock)[0].current.value).toBe(76);
		expect(reviewSeries(days, [manual], [manual], [], choice, clock)[0].current.value).toBe(75);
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
		const series = reviewSeries(days, rows, [], [], {}, clock);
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
		const series = reviewSeries(days, [], rows, [], {}, clock);
		expect(series.find((s) => s.metric === 'sleep')?.current.value).toBe(400);
		const longer = {
			...sleep,
			sample_id: 'other',
			observed_at: '2026-03-28T20:00:00Z',
			value: 470
		};
		const selected = reviewSeries(days, [], [longer, sleep], [night], {}, clock).find(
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

import { parseDate } from '@internationalized/date';
import { expect, it } from 'vitest';
import { history, monthRange, series, stamp, valueText, type Sample } from './history';

const today = parseDate('2026-03-29');
const day = today.toString();
const scale: Sample = {
	day,
	source_id: 'garmin-personal',
	profile: 'watch-a',
	priority: 10,
	group_id: 'first',
	sample_id: 'scale',
	revision: 2,
	metric: 'weight',
	definition: 'body_mass',
	unit: 'kg',
	quality: 'reported',
	value: 72.5002,
	observed_at: '2026-03-28T23:15:00Z',
	timezone: 'Europe/Warsaw'
};
const fat = {
	...scale,
	sample_id: 'fat',
	metric: 'body_fat',
	definition: 'mass_fraction',
	unit: 'percent',
	value: 0
};
const weighIns = (...rows: Sample[]) => history([day], series[0], rows)[0].entries;

it('pages across years without overlapping, skipping, or requesting more than 31 local days', () => {
	let range = monthRange(null, today);
	const dates = [];
	for (let i = 0; i < 48; i++) {
		expect(range.days.length).toBeLessThanOrEqual(31);
		dates.push(...range.days);
		const previous = monthRange(range.previous, today);
		expect(previous.next).toBe(range.month);
		range = previous;
	}
	expect(dates).toEqual(
		Array.from({ length: 1459 }, (_, i) => today.subtract({ days: i }).toString())
	);
	expect(dates).toContain('2024-02-29');
	expect(monthRange('0001-01', today).previous).toBeNull();
	for (const invalid of ['2026-04', '2020-13', '0000-01', '2026-2', 'bad']) {
		expect(monthRange(invalid, today).to).toBe(day);
	}
});

it('keeps manual weight untimed and attaches reported zero and derived mass only to their scale', () => {
	const manual = {
		...scale,
		sample_id: 'manual',
		source_id: 'manual',
		profile: '',
		priority: 0,
		group_id: undefined,
		observed_at: null,
		timezone: undefined,
		quality: 'manual',
		value: 69
	};
	const mass = {
		...scale,
		sample_id: 'mass',
		metric: 'fat_mass',
		definition: 'from_weight_and_body_fat',
		quality: 'derived',
		value: 0
	};
	const entries = weighIns(scale, fat, manual, mass);
	expect(entries.map(({ row }) => row.value)).toEqual([69, 72.5002]);
	expect(entries[0].parts).toBeNull();
	expect(stamp(manual)).toBe('Date only');
	expect(stamp(scale)).toContain('00:15:00');
	expect(valueText(scale)).toBe('72.5002 kg');
	expect(valueText(fat)).toBe('0 %');
	expect(entries[1].parts).toEqual([fat, null, null, null, null, mass, null]);
	// A correction can retract mass without withdrawing an earlier percentage.
	expect(weighIns({ ...scale, revision: 3, value: 71 }, fat)[0].parts?.[5]).toBeNull();
});

it('rejects orphaned, ambiguous and mismatched composition without joining by date or time', () => {
	expect(weighIns(fat)).toEqual([]);
	expect(weighIns({ ...scale, group_id: undefined }, fat)[0].parts).toBeNull();
	expect(weighIns(scale, { ...scale, sample_id: 'other' }, fat)[0].parts).toBeNull();
	expect(weighIns(scale, fat, { ...fat, sample_id: 'conflict' })[0].parts?.[0]).toBeNull();
	for (const mismatch of [
		{ source_id: 'other' },
		{ profile: 'watch-b' },
		{ group_id: 'second' },
		{ day: '2026-03-28' },
		{ observed_at: '2026-03-28T23:15:01Z' },
		{ unit: 'kg' },
		{ definition: 'other' }
	]) {
		expect(weighIns(scale, { ...fat, ...mismatch })[0].parts?.[0]).toBeNull();
	}
	const other = { ...scale, group_id: 'second', sample_id: 'other' };
	expect(weighIns(scale, other, fat).map((entry) => entry.parts?.[0])).toEqual([fat, null]);
});

it('keeps sleep on the API wake day with both local offsets and the reported duration', () => {
	const sleep = {
		...scale,
		metric: 'sleep',
		definition: 'total',
		unit: 'min',
		value: 345,
		observed_at: '2026-03-28T21:15:00Z',
		ended_at: '2026-03-29T05:10:00Z'
	};
	const days = history(
		[day, '2026-03-28'],
		series.find(([key]) => key === 'sleep')!,
		[sleep]
	);
	expect(days.map((d) => d.entries.length)).toEqual([1, 0]);
	expect(stamp(sleep)).toMatch(/28 Mar.*22:15:00 GMT\+1.*29 Mar.*07:10:00 GMT\+2/);
	expect(valueText(sleep)).toBe('345 min');
});

it('keeps comparable watch definitions separate and never carries prior readings into a new response', () => {
	const selected = series.find(([key]) => key === 'hrv')!;
	const hrv = { ...scale, metric: 'hrv', definition: 'garmin_overnight_average', unit: 'ms' };
	const rows = [hrv, { ...hrv, definition: 'rmssd' }, { ...hrv, room_id: 'other' }];
	expect(history([day], selected, rows)[0].entries).toEqual([{ row: hrv, parts: null }]);
	expect(history([day], selected, [])[0].entries).toEqual([]);
});

it('keeps effort and missing durations scoped to each workout window', () => {
	const selected = series.find(([key]) => key === 'session')!;
	const first = {
		...scale,
		metric: 'session',
		definition: 'training_duration',
		unit: 'min',
		ended_at: '2026-03-29T00:15:00Z',
		value: 60
	};
	const next = { ...first, group_id: 'second', sample_id: 'second' };
	const moving = { ...first, metric: 'training_moving', definition: 'moving_duration', value: 0 };
	const effect = {
		...next,
		metric: 'training_aerobic_effect',
		definition: 'garmin_training_effect',
		unit: 'score',
		value: 3.5
	};
	const rows = [
		first,
		next,
		moving,
		effect,
		{ ...moving, group_id: 'second', profile: 'other' },
		{ ...moving, group_id: 'second', ended_at: '2026-03-29T00:05:00Z' }
	];
	const entries = history([day], selected, rows)[0].entries;
	expect(entries[0].parts).toEqual([moving, null, null, null]);
	expect(entries[1].parts).toEqual([null, null, effect, null]);
	const shorter = { ...first, value: 20 };
	const staleMoving = { ...moving, value: 29 };
	const staleElapsed = {
		...moving,
		metric: 'training_elapsed',
		definition: 'elapsed_duration',
		value: 19
	};
	expect(
		history([day], selected, [shorter, staleMoving, staleElapsed])[0].entries[0].parts
	).toEqual([null, null, null, null]);
	expect(history([day], selected, [effect])[0].entries).toEqual([]);
});

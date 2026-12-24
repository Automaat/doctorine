import { describe, expect, it } from 'vitest';
import type { Sync } from './review';
import { changeText, columnName, connections, syncProblem, weekdayLetters } from './words';

const sync: Sync = {
	source_id: 'garmin-personal',
	profile: 'one',
	metric: 'steps',
	state: 'ok',
	last_success: '2026-03-29T08:00:00Z',
	lag_seconds: 60
};

describe('changeText', () => {
	it.each([
		['steps', 'count', 1093.17, '+1,093'],
		['sleep', 'min', -13.6, '−14 min'],
		['sleep', 'min', 75, '+1 h 15 min'],
		['weight', 'kg', -0.12, '−0.1'],
		['resting_heart_rate', 'bpm', 0.83, '+1'],
		['stress', 'score', 0.2, 'no change']
	])('prints a %s change with its sign', (metric, unit, value, text) => {
		expect(changeText({ metric, unit, change: { count: 2, value } } as never)).toBe(text);
	});

	it('gives nothing when no weekday can be compared', () => {
		expect(
			changeText({ metric: 'steps', unit: 'count', change: { count: 0, value: null } } as never)
		).toBeNull();
	});
});

it('names columns and weekdays briefly in both languages', () => {
	expect(columnName({ metric: 'hrv', definition: 'rmssd' } as never)).toBe('HRV RMSSD');
	expect(weekdayLetters('2026-03-29')).toBe('Su');
	document.documentElement.lang = 'pl';
	expect(columnName({ metric: 'resting_heart_rate', definition: '' } as never)).toBe('Tętno');
	expect(weekdayLetters('2026-03-25')).toBe('śr');
});

it('groups sync states by connection and keeps only what is late', () => {
	const old = { ...sync, metric: 'hrv', last_success: '2026-03-27T08:00:00Z', lag_seconds: 90000 };
	const denied = { ...sync, metric: 'sleep', state: 'denied', last_success: null };
	const [garmin, other] = connections([sync, old, denied, { ...sync, profile: 'two' }]);
	expect(garmin).toMatchObject({ count: 3, last: sync.last_success, late: [old, denied] });
	expect(other.late).toEqual([]);
	expect(syncProblem(old)).toBe('over a day ago');
	expect(syncProblem(denied)).toBe('access denied');
});

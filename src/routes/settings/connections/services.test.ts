import { describe, expect, it, vi } from 'vitest';
import type { Client } from '$lib/deviceSync';
import type { Sync } from '../../weekly/review';
import { services, type Answers } from './services';

vi.mock('$lib/apiClient', () => ({ api: {} }));

const now = new Date(2026, 11, 24, 9, 30).getTime();
const ago = (hours: number) => new Date(now - hours * 3_600_000).toISOString();
const nothing: Answers = {
	clients: [],
	consents: [],
	health: [],
	healthExport: { timezone: '', metrics: null, expires_at: null, last_sync: null, active: false },
	withings: {
		available: false,
		connected: false,
		denied: false,
		incomplete: 0,
		retry_at: null,
		last_update: 0,
		more: false
	},
	home: {
		available: false,
		saved: false,
		connected: false,
		rooms: [],
		room_id: '',
		today: '',
		timezone: '',
		health: null
	}
};
const client: Client = {
	id: 1,
	account_id: 1,
	scopes: { calendar: 3 },
	created_at: ago(48),
	expires_at: ago(-48),
	last_sync: ago(1),
	revoked_at: null,
	cursor: 0
};
const calendar = { source: 'device', purpose: 'calendar', granted: true, revision: 3 };
const garmin: Sync = {
	source_id: 'garmin-personal',
	profile: 'synthetic',
	metric: 'sleep',
	state: 'ok',
	last_success: ago(2),
	lag_seconds: 7200
};
const look = (answers: Partial<Answers>, name: string) => {
	const { state, note } = services({ ...nothing, ...answers }, now).find(
		(service) => service.name === name
	)!;
	return [state, note];
};

describe('connection states', () => {
	it('lists every service, and says what each one brings until it is connected', () => {
		const all = services(nothing, now);
		expect(all.map(({ name }) => name)).toEqual([
			'Phone and computer',
			'Garmin',
			'Google Calendar',
			'Health Auto Export',
			'Withings',
			'Home Assistant'
		]);
		expect(all.every(({ state }) => state === 'disconnected')).toBe(true);
	});

	it('keeps one failed answer apart from the rest', () => {
		expect(look({ withings: null }, 'Withings')).toEqual([null, 'Could not be checked']);
		expect(look({ withings: null }, 'Garmin')[0]).toBe('disconnected');
	});

	it.each<[string, Partial<Answers>, string, string, string]>([
		[
			'a paired device',
			{ clients: [client], consents: [calendar] },
			'Phone and computer',
			'connected',
			'Latest data today, 08:30'
		],
		[
			'a calendar-only device',
			{ clients: [client], consents: [calendar] },
			'Google Calendar',
			'connected',
			'Latest data today, 08:30'
		],
		[
			'a device that sends more than the calendar',
			{ clients: [{ ...client, scopes: { calendar: 3, work: 1 } }], consents: null },
			'Google Calendar',
			'disconnected',
			'Meetings, busy time and days off'
		],
		[
			'a changed consent',
			{ clients: [client], consents: [{ ...calendar, revision: 5 }] },
			'Phone and computer',
			'attention',
			'Consent changed, pair again. Latest data today, 08:30'
		],
		[
			'an expired key',
			{ clients: [{ ...client, expires_at: ago(1) }] },
			'Phone and computer',
			'attention',
			'Key expired, pair again'
		],
		[
			'a revoked device',
			{ clients: [{ ...client, revoked_at: ago(1) }] },
			'Phone and computer',
			'disconnected',
			'Journal, Apple Health and Mac apps'
		],
		[
			'one missing Garmin measurement',
			{ health: [garmin, { ...garmin, metric: 'hrv', state: 'missing', lag_seconds: 300_000 }] },
			'Garmin',
			'connected',
			'Latest data today, 07:30'
		],
		[
			'a late watch',
			{ health: [{ ...garmin, last_success: ago(25), lag_seconds: 90_000 }] },
			'Garmin',
			'attention',
			'Data is running late. Latest data yesterday, 08:30'
		],
		[
			'a watch that refuses access',
			{ health: [garmin, { ...garmin, metric: 'hrv', state: 'denied' }] },
			'Garmin',
			'attention',
			'Garmin denied access. Latest data today, 07:30'
		],
		[
			'an active phone key without data',
			{ healthExport: { ...nothing.healthExport!, active: true, expires_at: ago(-9) } },
			'Health Auto Export',
			'connected',
			'No data yet'
		],
		[
			'an expired phone key',
			{ healthExport: { ...nothing.healthExport!, expires_at: ago(9) } },
			'Health Auto Export',
			'attention',
			'Key expired, make a new one'
		],
		[
			'a refused Withings account',
			{ withings: { ...nothing.withings!, available: true, connected: true, denied: true } },
			'Withings',
			'attention',
			'Withings denied access'
		],
		[
			'rooms with missing readings',
			{
				home: {
					...nothing.home!,
					available: true,
					saved: true,
					connected: true,
					health: { state: 'missing', checked_at: ago(3) }
				}
			},
			'Home Assistant',
			'attention',
			'Some readings are missing. Latest data today, 06:30'
		],
		[
			'a home that was disconnected but keeps its history',
			{ home: { ...nothing.home!, available: true, saved: true } },
			'Home Assistant',
			'disconnected',
			'Bedroom CO₂ and conditions at home'
		]
	])('describes %s', (_, answers, name, state, note) => {
		expect(look(answers, name)).toEqual([state, note]);
	});
});

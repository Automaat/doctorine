import { parseDate } from '@internationalized/date';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Experiment } from '$lib/experiments';
import type { TestOrder } from '$lib/types';
import type { PageData } from './$types';
import Page from './+page.svelte';
import { reviewDays, type Reading, type Sync } from './review';

vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/weekly') } }));
vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

afterEach(cleanup);

const day = '2026-03-29';
const weight: Reading = {
	day,
	metric: 'weight',
	definition: 'body_mass',
	unit: 'kg',
	value: 70,
	observed_at: null,
	source_id: 'manual',
	profile: '',
	priority: 0,
	quality: 'manual',
	sample_id: '4',
	revision: 1
};
const scale: Reading = {
	...weight,
	value: 72,
	source_id: 'withings',
	priority: 10,
	profile: 'synthetic',
	quality: 'measured',
	observed_at: '2026-03-28T23:15:00Z',
	timezone: 'Europe/Warsaw',
	revision: 2
};
const sleep: Reading = {
	...scale,
	metric: 'sleep',
	definition: 'total',
	unit: 'min',
	value: 411,
	source_id: 'garmin-personal',
	sample_id: 'night',
	observed_at: '2026-03-28T21:00:00Z',
	ended_at: '2026-03-29T05:00:00Z'
};
const night = {
	day,
	room_id: 'east',
	start: '2026-03-28T22:00:00+01:00',
	end: '2026-03-29T07:00:00+02:00',
	fallback: false,
	sleep_source_id: 'garmin-personal',
	sleep_profile: 'synthetic',
	sleep_sample_id: 'night',
	average_ppm: null,
	peak_ppm: 800,
	covered_seconds: 600,
	duration_seconds: 28800
};
const sync: Sync = {
	source_id: 'garmin-personal',
	profile: '0123456789abcdef',
	metric: 'hrv',
	state: 'missing',
	last_success: '2026-03-27T09:00:00Z',
	lag_seconds: 180000
};
const order = {
	id: 9,
	requirements: [['tsh']],
	candidates: [],
	reason: 'Scheduled review',
	today: day,
	due_on: day
} as unknown as TestOrder;
const experiment = {
	id: 2,
	plan: {
		habit: 'walk',
		outcome: 'energy',
		start_on: '2026-03-23',
		order: 'ABBA',
		time_zone: 'Europe/Warsaw'
	},
	today: day,
	last_due: day,
	end_on: '2026-04-19',
	complete: false,
	stopped_on: '',
	decision: '',
	entries: { [day]: { score: 5, adhered: true, confounder: '', secondary: null } }
} as unknown as Experiment;

function data(changes: Partial<PageData> = {}): PageData {
	return {
		user: null,
		days: reviewDays(day, parseDate(day)),
		clock: { today: day, instant: Date.parse(`${day}T10:00:00Z`) },
		daily: [weight, sleep, { ...scale, day: '2026-03-22', value: 71 }],
		samples: [weight, scale, sleep],
		nights: [night],
		health: [sync],
		events: [],
		experiments: [experiment],
		plan: { orders: [order], unverified: false },
		...changes
	} as PageData;
}

const row = (name: string) => screen.getByText(name, { selector: '.name' }).closest('li')!;
const open = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }));

describe('weekly review', () => {
	it('shows each average with its change and lists the week day by day', () => {
		render(Page, { data: data() });
		expect(screen.getByText('23 Mar – 29 Mar 2026 · today is still in progress')).toBeTruthy();
		expect(row('Sleep').textContent).toContain('6 h 51 min');
		expect(row('Weight').textContent).toMatch(/70\s*kg/);
		expect(row('Weight').textContent).toContain('nothing to compare');
		const table = screen.getAllByRole('table')[0];
		expect(within(table).getAllByRole('button')).toHaveLength(7);
		expect(within(table).getByRole('row', { name: /Sun,? 29 Mar.*6 h 51 min.*70/ })).toBeTruthy();
	});

	it('recalculates the week for another weigh-in, only in this view', async () => {
		const past = { today: '2026-03-31', instant: Date.parse('2026-03-31T10:00:00Z') };
		render(Page, { data: data({ clock: past }) });
		expect(row('Weight').textContent).toContain('change −1');
		await open(/Sun,? 29 Mar/);
		expect(screen.getByText('New source from this day')).toBeTruthy();
		const choice = screen.getByRole('combobox', { name: /Weigh-in to use/ });
		expect(
			within(choice)
				.getAllByRole('option')
				.map((option) => option.textContent)
		).toEqual(['70 kg · added by hand · no time', '72 kg · Withings · 00:15']);
		await fireEvent.change(choice, {
			target: { value: (choice as HTMLSelectElement).options[1].value }
		});
		expect(row('Weight').textContent).toContain('change +1');
		expect(screen.queryByText('New source from this day')).toBeNull();
	});

	it('keeps sources, bedroom air and gaps inside the opened day, without identifiers', async () => {
		const { container } = render(Page, { data: data() });
		expect(screen.queryByText(/CO₂/)).toBeNull();
		await open(/Sun,? 29 Mar/);
		expect(screen.getByText('CO₂ no average, peak 800 ppm')).toBeTruthy();
		expect(
			screen.getByText('room east · 22:00–07:00 · during sleep · measured 10 min of 8 h')
		).toBeTruthy();
		expect(screen.getByText(/No data · .*Steps/)).toBeTruthy();
		expect(screen.getByRole('link', { name: 'View entries' }).getAttribute('href')).toBe(
			'/weights'
		);
		expect(container.textContent).not.toMatch(
			/0123456789abcdef|garmin-personal|2026-03-|\bnight\b/
		);
	});

	it('says when a night has only fixed hours', async () => {
		render(Page, { data: data({ nights: [{ ...night, fallback: true, average_ppm: 740 }] }) });
		await open(/Sun,? 29 Mar/);
		expect(screen.getByText('CO₂ average 740 ppm, peak 800 ppm')).toBeTruthy();
		expect(screen.getByText(/fixed hours, as no sleep was measured/)).toBeTruthy();
		expect(screen.queryByText(/during sleep/)).toBeNull();
	});

	it('lists what is due and the running experiment, and counts the rest', () => {
		const later = { ...order, id: 10, reason: 'Later one', due_on: '2027-01-01' };
		render(Page, { data: data({ plan: { orders: [later, order], unverified: false } }) });
		expect(screen.getByRole('link', { name: 'Scheduled review' }).getAttribute('href')).toBe(
			'/#order-9'
		);
		expect(screen.getByText('Due today')).toBeTruthy();
		expect(screen.queryByText('Later one')).toBeNull();
		expect(screen.getByText(/Later: 1 follow-up\./)).toBeTruthy();
		const habit = screen.getByRole('link', { name: 'Walk for 10 minutes after lunch' });
		expect(habit.getAttribute('href')).toBe('/experiments?id=2');
		expect(habit.parentElement?.textContent).toContain('Day 7 of 28 · today: usual day');
		expect(habit.parentElement?.textContent).toMatch(/entries this week\s+1\s+of\s+7/);
	});

	it.each([
		[{ orders: null, unverified: true }, 'The follow-up plan is not available for this account'],
		[{ orders: null, unverified: false }, 'Could not load follow-ups. Please try again']
	])('never reads a missing plan as an empty one', (plan, message) => {
		render(Page, { data: data({ plan }) });
		expect(screen.getByText(message)).toBeTruthy();
		expect(screen.queryByText(/No open follow-ups/)).toBeNull();
	});

	it('keeps single readings when the daily series fails and says what is late', () => {
		render(Page, { data: data({ daily: null, nights: null, events: null }) });
		expect(screen.getByRole('alert').textContent).toContain('Daily measurements could not load');
		expect(row('Sleep').textContent).toContain('6 h 51 min');
		expect(screen.getByText(/Data is running late · Overnight HRV/)).toBeTruthy();
		expect(screen.getByText('Could not load bedroom air readings')).toBeTruthy();
		expect(screen.getByText('Could not load treatment history')).toBeTruthy();
	});

	it('keeps a past decision that belongs to the week and reads in Polish', () => {
		document.documentElement.lang = 'pl';
		const decided = { ...experiment, decision: 'repeat', stopped_on: day } as Experiment;
		render(Page, { data: data({ experiments: [decided] }) });
		expect(screen.getByRole('heading', { name: 'Tydzień', level: 1 })).toBeTruthy();
		expect(screen.getByText('Powtarzam')).toBeTruthy();
		expect(row('Sen').textContent).toContain('6 h 51 min');
	});
});

import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { toast } from '@smykla-skalski/sui';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api, ApiError } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import { acts, choose } from '../testing';
import Timeline from './Timeline.svelte';
import { clockText, dayFacts, shiftDay, type Day } from './timeline';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {
		constructor(readonly status: number) {
			super('raw detail');
		}
	}
}));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));
beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	vi.resetAllMocks();
});
const trip = {
	source: 'doctorine',
	client_id: 'trip',
	revision: 2,
	kind: 'context',
	context: 'travel',
	confirmed: true,
	observed_at: '2026-02-01T22:34:12.123456+05:45',
	ended_at: '2026-02-03T08:40:00-03:30',
	day: '2026-02-01'
};
const clock = {
	kind: 'sleep',
	source_id: 'watch',
	started_at: '2026-02-03T22:00:00Z',
	ended_at: '2026-02-04T06:00:00Z',
	start_offset_minutes: 0,
	end_offset_minutes: 0,
	start_provenance: 'device',
	end_provenance: 'device'
};
const button = (name: string) => screen.getByRole('button', { name });
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
const options = /^Period options/;
function setup(granted = true, periods: (typeof trip)[] = [], adding = false) {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents'
			? [{ source: 'doctorine', purpose: 'journal', granted }]
			: {
					periods,
					days: [
						{
							day: '2026-02-04',
							clock_status: 'stale',
							clocks: [clock],
							after_return: periods.length ? [1] : null,
							labels: ['home'],
							conflicts: ['presence'],
							signals: [{ source: 'summary', label: 'away', as_of: '2026-02-04' }],
							readings: [
								{
									source_id: 'watch',
									profile: 'a',
									metric: 'sleep',
									definition: 'total',
									value: 400,
									unit: 'min',
									quality: 'measured',
									original_day: '2026-02-03',
									alignment: 'device'
								}
							],
							ratings: [
								{
									source: 'doctorine',
									observed_at: '2026-02-04T08:00:00Z',
									mood: 3,
									energy: 4,
									recovery: 2
								}
							]
						},
						{
							day: '2026-02-05',
							clock_status: 'absent',
							after_return: null,
							labels: null,
							conflicts: null,
							signals: null,
							readings: null,
							ratings: null
						}
					]
				}
	);
	render(Timeline, { account: 1, initial: '2026-02-01', adding });
}
it('pairs each score with a distinct label and counts the clock intervals per day', async () => {
	setup();
	const day = await screen.findByRole('heading', { name: 'Wed 4 Feb', level: 3 });
	const row = within(day.closest('li') as HTMLElement);
	expect(
		row
			.getAllByRole('term')
			.map((term) => [term.textContent, term.nextElementSibling?.textContent?.trim()])
	).toEqual([
		['Energy', '4/5'],
		['Mood', '3/5'],
		['Recovery', '2/5'],
		['Sleep', '6 h 40 min']
	]);
	expect(screen.getByText('time zone known only from the day before · 1 interval')).toBeTruthy();
	expect(screen.getByText('no time zone evidence · 0 intervals')).toBeTruthy();
});
it('counts multiple intervals even when they come from the same source', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce({
			periods: [],
			days: [
				{
					day: '2026-02-04',
					clock_status: 'device',
					clocks: [
						clock,
						{
							...clock,
							kind: 'session',
							started_at: '2026-02-04T08:00:00Z',
							ended_at: '2026-02-04T09:00:00Z'
						}
					]
				}
			]
		});
	render(Timeline, { account: 1, initial: '2026-02-01' });
	expect(await screen.findByText('time zone from the device · 2 intervals')).toBeTruthy();
});
it('requires confirmation even when correcting a trip and retains offsets and precision', async () => {
	setup(true, [trip]);
	await choose(options, 'Correct');
	expect(screen.getByText('Day 1 after return')).toBeTruthy();
	expect(screen.getByText(/in the source\s+3 Feb/)).toBeTruthy();
	expect(fact('HRV')).toBe('0/2');
	expect((screen.getByLabelText('Departure') as HTMLInputElement).value).toBe('2026-02-01');
	await fireEvent.input(screen.getByLabelText('Return (optional)'), {
		target: { value: '2026-02-04' }
	});
	await fireEvent.click(button('Save period'));
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByLabelText('I confirm this trip: 1 Feb – 4 Feb 2026'));
	await fireEvent.click(button('Save period'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
			account_id: 1,
			entry: { ...trip, day: undefined, revision: 3, ended_at: '2026-02-04T08:40:00-03:30' }
		})
	);
	expect(toast).toHaveBeenCalledExactlyOnceWith({ title: 'Period saved' });
});
it('takes the confirmation of a trip back when its dates change', async () => {
	setup(true, [trip]);
	await choose(options, 'Correct');
	await fireEvent.click(screen.getByLabelText(/^I confirm this trip/));
	await fireEvent.input(screen.getByLabelText('Return (optional)'), { target: { value: '' } });
	const confirmed = screen.getByLabelText(
		'I confirm this trip: 1 Feb 2026, no return date'
	) as HTMLInputElement;
	expect(confirmed.checked).toBe(false);
	await fireEvent.click(button('Save period'));
	expect(api.post).not.toHaveBeenCalled();
});
it('keeps overlapping signals separate and saves a manual label without an inferred trip', async () => {
	setup();
	expect(await screen.findByText('Conflicting data: where you were')).toBeTruthy();
	expect(screen.getByText(/summary: possibly\s+away/)).toBeTruthy();
	await fireEvent.click(button('Add period'));
	await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'leave' } });
	expect(screen.queryByLabelText(/^I confirm this trip/)).toBeNull();
	await fireEvent.click(button('Save period'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/journal', {
			account_id: 1,
			entry: expect.objectContaining({
				kind: 'context',
				context: 'leave',
				confirmed: undefined,
				ended_at: undefined,
				revision: 1
			})
		})
	);
});
it('ends a period at the close of its last day and opens the times that need a look', async () => {
	setup(true, [], true);
	await fireEvent.input(await screen.findByLabelText('First day'), {
		target: { value: '2026-02-02' }
	});
	await fireEvent.input(screen.getByLabelText('Last day (optional)'), {
		target: { value: '2026-02-02' }
	});
	const offset = screen.getByLabelText('End, UTC offset');
	await fireEvent.input(offset, { target: { value: 'local' } });
	await fireEvent.click(button('Save period'));
	await screen.findByText('Check the times and the time zone');
	expect(offset.closest('details')?.open).toBe(true);
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.input(offset, { target: { value: '+05:45' } });
	await fireEvent.click(button('Save period'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/journal', {
			account_id: 1,
			entry: expect.objectContaining({
				observed_at: expect.stringMatching(/^2026-02-02T12:00:00[+-]/),
				ended_at: '2026-02-02T23:59:00+05:45'
			})
		})
	);
});
it.each([
	[400, 'Check the dates. The end must follow the start'],
	[403, 'The journal is off, so nothing was saved'],
	[409, 'This period changed. Reload the page and correct it again'],
	[500, 'The change is not confirmed. Reload the page and check']
])('keeps the form open and explains status %i without raw details', async (status, text) => {
	setup();
	await fireEvent.click(await screen.findByRole('button', { name: 'Add period' }));
	vi.mocked(api.post).mockRejectedValueOnce(new ApiError(status, ''));
	await fireEvent.click(button('Save period'));
	await screen.findByText(text);
	expect(screen.getByRole('dialog')).toBeTruthy();
	expect(screen.queryByText('raw detail')).toBeNull();
	expect(toast).not.toHaveBeenCalled();
});
it('allows withdrawal after revocation while blocking new periods', async () => {
	setup(false, [trip]);
	await screen.findByText(/The journal is off/);
	expect(screen.queryByRole('button', { name: 'Add period' })).toBeNull();
	const [correct] = (await acts(options)).items;
	expect(correct.name).toMatch(/^Correct/);
	expect(correct.item.getAttribute('aria-disabled')).toBe('true');
	await choose(options, 'Withdraw');
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(button('Withdraw period'));
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 1,
		entry: { source: 'doctorine', client_id: 'trip', revision: 3, withdrawn: true }
	});
});
it('opens the week after a return', async () => {
	setup(true, [trip]);
	await choose(options, 'Week after return');
	await waitFor(() =>
		expect(api.get).toHaveBeenLastCalledWith('/api/journal/timeline', {
			query: { from: '2026-02-04', to: '2026-02-10' }
		})
	);
});
it('does not present a failed load as empty data', async () => {
	vi.mocked(api.get).mockRejectedValueOnce(new Error());
	render(Timeline, { account: 1 });
	expect(await screen.findByText('The week could not load')).toBeTruthy();
	expect(screen.queryByRole('button', { name: 'Add period' })).toBeNull();
	expect(screen.queryByText('Periods')).toBeNull();
});
it('keeps a day with nothing recorded to one quiet line', async () => {
	setup();
	const heading = await screen.findByRole('heading', { name: 'Thu 5 Feb', level: 3 });
	const row = heading.closest('li') as HTMLElement;
	expect(within(row).getByText('no data')).toBeTruthy();
	expect(row.textContent?.replace(/\s+/g, ' ').trim()).toBe('Thu 5 Feb no data');
});
it('names each value of a day once and orders repeated ones by time', () => {
	const rating = { source: 'doctorine', observed_at: '2026-02-04T14:00:00Z', recovery: 2 };
	const facts = dayFacts({
		ratings: [rating, { ...rating, observed_at: '2026-02-04T09:00:00Z', recovery: 5 }],
		readings: [
			{ metric: 'steps', definition: 'daily_total', value: 9000, unit: 'count' },
			{ metric: 'sleep', definition: 'total', value: 400, unit: 'min' }
		]
	} as Day);
	expect(facts).toEqual([
		{ label: 'Recovery', value: '5/5, 2/5' },
		{ label: 'Sleep', value: '6 h 40 min' },
		{ label: 'Steps', value: '9,000' }
	]);
});
it('formats each clock independently across local midnight and calendar changes', () => {
	expect(shiftDay('2026-12-31', 1)).toBe('2027-01-01');
	expect(shiftDay('2026-02-30', 1)).toBe('');
	expect(clockText('2026-01-01T23:30:00Z', 345, 'device')).toBe(
		'2 Jan 2026, 05:15 UTC+05:45, from the device'
	);
	expect(clockText('2026-01-01T01:00:00Z', -210, 'profile')).toBe(
		'31 Dec 2025, 21:30 UTC-03:30, from the profile'
	);
	expect(clockText('2026-01-01T01:00:00Z', 0, 'device')).toContain('UTC+00:00');
	expect(clockText('2026-01-01T01:00:00Z', null, 'unknown')).toContain('time zone unknown');
});

it('keeps individual and uncertain Telegram scores distinct at the same time', () => {
	const base = { source: 'telegram', observed_at: '2026-02-01T08:30:00+01:00' };
	const facts = dayFacts({
		ratings: [
			{ ...base, energy: 3, telegram_context: 'menu' },
			{ ...base, score: 'sleepiness', value: 1, telegram_context: 'unknown' },
			{ ...base, energy: 4, telegram_context: 'morning' }
		]
	} as Day);
	expect(facts).toEqual([
		{
			label: 'Energy',
			value:
				'3/5 · Telegram · individual rating · reply time unknown, 4/5 · Telegram · morning interview · reply time unknown'
		},
		{ label: 'Sleepiness', value: '1/5 · Telegram · unknown context · reply time unknown' }
	]);
});
it.each([
	['en', 'received 2 Feb 2026, 00:04 UTC+01:00', 'reply time unknown', 'received 23:50 UTC'],
	['pl', 'odebrano 2 lut 2026, 00:04 UTC+01:00', 'czas odpowiedzi nieznany', 'odebrano 23:50 UTC']
])(
	'shows server receipt independently of the evening prompt in %s',
	(lang, next, unknown, same) => {
		document.documentElement.lang = lang;
		const receipt = (received_at?: string) =>
			dayFacts({
				day: '2026-02-01',
				ratings: [
					{
						source: 'telegram',
						telegram_context: 'evening',
						observed_at: '2026-02-01T23:41:00+01:00',
						energy: 3,
						received_at
					}
				]
			} as Day)[0].value;
		expect(receipt('2026-02-02T00:04:00.000000+01:00')).toContain(next);
		expect(receipt('2026-02-01T23:50:00.000000Z')).toContain(same);
		expect(receipt()).toContain(unknown);
		expect(receipt()).not.toContain('23:41');
	}
);
it('discards the previous snapshot when the page is restored', async () => {
	setup();
	await waitFor(() => expect(fact('HRV')).toBe('0/2'));
	await fireEvent(window, new Event('pagehide'));
	expect(screen.queryByText('HRV')).toBeNull();
	await fireEvent(window, new Event('pageshow'));
	await waitFor(() => expect(api.get).toHaveBeenCalledTimes(4));
});

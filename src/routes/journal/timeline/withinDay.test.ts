import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Timeline from './Timeline.svelte';
import WithinDay from './WithinDay.svelte';
import { coverage, dayFacts, type Day, type Report } from './timeline';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));

afterEach(() => {
	cleanup();
	document.documentElement.lang = 'en';
	vi.resetAllMocks();
});

const early = '2026-10-25T02:55:00+02:00';
const late = '2026-10-25T02:05:00+01:00';

const day: Day = {
	day: '2026-10-25',
	clock_status: 'absent',
	clocks: null,
	labels: null,
	conflicts: null,
	after_return: null,
	readings: null,
	signals: null,
	changes: { energy: 0 },
	ratings: [
		{ source: 'doctorine', provenance: 'routine', observed_at: early, energy: 3 },
		{ source: 'telegram', telegram_context: 'morning', observed_at: late, energy: 3 },
		{ source: 'telegram', telegram_context: 'menu', observed_at: late, energy: 1 },
		{
			source: 'telegram',
			telegram_context: 'unknown',
			observed_at: late,
			score: 'sleepiness',
			value: 4
		}
	]
};
const report: Report = {
	account_id: 1,
	journal_enabled: true,
	telegram_reporting: true,
	periods: [],
	days: [day]
};

it.each([
	[
		'en',
		'Manual · routine rating',
		'morning interview',
		'individual rating',
		'unknown context',
		'No rating',
		'No change (0)',
		'Too few comparable ratings'
	],
	[
		'pl',
		'Ręcznie · regularna ocena',
		'ankieta poranna',
		'pojedyncza ocena',
		'nieznany kontekst',
		'Brak oceny',
		'Bez zmiany (0)',
		'Za mało porównywalnych ocen'
	]
])(
	'keeps observations and gaps accessible in %s',
	(lang, manual, interview, menu, unknown, missing, zero, sparse) => {
		document.documentElement.lang = lang;
		const { container } = render(WithinDay, { report });
		expect(screen.getAllByRole('term')).toHaveLength(3);
		expect(screen.getAllByRole('listitem')).toHaveLength(4);
		const clocks = Array.from(container.querySelectorAll('time'));
		expect(clocks.map((node) => node.dateTime)).toEqual([early, late, late, late]);
		expect(clocks[0].textContent).toBe('02:55:00 UTC+02:00');
		expect(clocks[1].textContent).toBe('02:05:00 UTC+01:00');
		for (const text of [manual, interview, menu, unknown, missing, zero, sparse]) {
			expect(container.textContent).toContain(text);
		}
	}
);

it('counts dates once and orders the compact view by instant across offsets', () => {
	const dates = [day, { ...day, day: '2026-10-26', ratings: null }];
	expect(
		coverage(dates, true)
			.slice(3)
			.map((item) => item.days)
	).toEqual([0, 1, 1, 0]);
	expect(coverage(dates, false).map((item) => item.label)).not.toContain('Energy');
	expect(
		dayFacts({
			...day,
			ratings: [
				{ source: 'doctorine', observed_at: late, energy: 2 },
				{ source: 'device', observed_at: early, energy: 5 }
			]
		})
	).toEqual([{ label: 'Energy', value: '5/5, 2/5' }]);
});

it('distinguishes a missing grant from an authorized day with no readings', () => {
	const empty = { ...report, days: [{ ...day, changes: undefined, ratings: null }] };
	render(WithinDay, { report: empty });
	expect(screen.getAllByText('No rating')).toHaveLength(3);
	expect(screen.queryByText(/consent/)).toBeNull();
	cleanup();
	render(WithinDay, { report: { ...empty, telegram_reporting: false } });
	expect(screen.getByText(/excluded by your consent settings/)).toBeTruthy();
	cleanup();
	render(WithinDay, { report: { ...empty, journal_enabled: false, telegram_reporting: false } });
	expect(screen.getByText('Journal consent is off.')).toBeTruthy();
	expect(screen.queryByText('No rating')).toBeNull();
});

it.each([
	['en', 'since you last enabled reporting'],
	['pl', 'od ostatniego wyrażenia zgody na raportowanie']
])(
	'explains the history limit in %s even with no ratings and details closed',
	async (lang, notice) => {
		document.documentElement.lang = lang;
		const empty = { ...report, days: [{ ...day, changes: undefined, ratings: null }] };
		vi.mocked(api.get)
			.mockResolvedValueOnce({ ...empty, telegram_history: 'new' })
			.mockResolvedValueOnce({ ...empty, telegram_history: 'all' });
		render(Timeline, { account: 1, initial: day.day });
		expect(await screen.findByText(new RegExp(notice))).toBeTruthy();
		await fireEvent(window, new Event('pagehide'));
		await fireEvent(window, new Event('pageshow'));
		await screen.findByText(lang === 'en' ? 'Within-day ratings' : 'Oceny w ciągu dnia');
		expect(screen.queryByText(new RegExp(notice))).toBeNull();
	}
);

it('removes a snapshot on page hide and rejects another account on restore', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce(report)
		.mockResolvedValueOnce({ ...report, account_id: 2 });
	render(Timeline, { account: 1, initial: day.day });
	const summary = await screen.findByText('Within-day ratings');
	await fireEvent.click(summary);
	expect(screen.getByText('02:55:00 UTC+02:00')).toBeTruthy();
	await fireEvent(window, new Event('pagehide'));
	expect(screen.queryByText('02:55:00 UTC+02:00')).toBeNull();
	await fireEvent(window, new Event('pageshow'));
	expect(await screen.findByText('The week could not load')).toBeTruthy();
	expect(screen.queryByText(/morning interview/)).toBeNull();
});

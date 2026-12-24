import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { habits, type Experiment } from '$lib/experiments';
import { stubDialogs } from '$lib/testDialogs';
import Page from './+page.svelte';

const address = vi.hoisted(() => ({ url: new URL('https://example.test/experiments') }));
vi.mock('$app/state', () => ({ page: address }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

beforeAll(stubDialogs);

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	address.url = new URL('https://example.test/experiments');
});

const catalog = {
	available: [
		{ habit: 'wind_down', reason: 'Changes only timing.' },
		{ habit: 'ventilation', reason: 'No monitor needed.' }
	],
	excluded: ['Walking is hidden because you chose seated movement.']
};

function experiment(changes: Partial<Experiment> = {}): Experiment {
	const comparison = {
		weeks: [
			{ count: 6, mean: 5 },
			{ count: 6, mean: 7 },
			{ count: 5, mean: 6 },
			{ count: 5, mean: 5 }
		],
		difference: 1.55,
		conclusion: '',
		reason: 'The four weeks are still in progress.'
	};
	return {
		id: 4,
		version: 3,
		plan: {
			habit: 'reading',
			outcome: 'energy',
			threshold: 1,
			previous_day: true,
			time_zone: 'Europe/Warsaw',
			start_on: '2026-03-02',
			order: 'ABBA'
		},
		today: '2026-03-11',
		last_due: '2026-03-10',
		end_on: '2026-03-29',
		complete: false,
		stopped_on: '',
		decision: '',
		entries: { '2026-03-09': { score: 8, adhered: true, confounder: 'Travel', secondary: 6 } },
		all: comparison,
		unflagged: comparison,
		...changes
	};
}

const show = (experiments: Experiment[]) =>
	render(Page, { props: { data: { user: null, experiments } as never } });

describe('starting an experiment', () => {
	it('offers only returned routines and submits the choice that matches the displayed reason', async () => {
		const fetch = vi
			.fn()
			.mockResolvedValueOnce(Response.json(catalog))
			.mockResolvedValueOnce(
				Response.json({ detail: 'Preferences changed. Reload.' }, { status: 422 })
			);
		vi.stubGlobal('fetch', fetch);
		show([]);
		await screen.findByText('Changes only timing.');
		expect(screen.getByText('Walking is hidden because you chose seated movement.')).toBeTruthy();
		expect(fetch).toHaveBeenCalledWith(
			'/api/experiments/presets',
			expect.objectContaining({ method: 'GET' })
		);
		const group = screen.getByRole('radiogroup', { name: 'Pick one habit' });
		expect(
			within(group)
				.getAllByRole('radio')
				.map((radio) => (radio as HTMLInputElement).labels?.[0]?.textContent)
		).toEqual([
			expect.stringContaining(habits().wind_down),
			expect.stringContaining(habits().ventilation)
		]);
		await fireEvent.click(screen.getByRole('button', { name: 'Start experiment' }));
		expect(fetch).toHaveBeenCalledTimes(1);
		const ventilation = within(group).getByRole('radio', { name: habits().ventilation });
		expect(
			document.getElementById(ventilation.getAttribute('aria-describedby')!)?.textContent
		).toBe('No monitor needed.');
		await fireEvent.click(ventilation);
		await fireEvent.click(screen.getByRole('button', { name: 'Start experiment' }));
		await screen.findByText('Preferences changed. Reload.');
		expect(fetch).toHaveBeenLastCalledWith(
			'/api/experiments',
			expect.objectContaining({ method: 'POST' })
		);
		expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({
			habit: 'ventilation',
			outcome: 'energy',
			threshold: 1,
			previous_day: true,
			time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone
		});
	});

	it('does not fall back to unfiltered routines if preferences cannot be loaded', async () => {
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({}, { status: 500 })));
		show([]);
		await screen.findByText('Habits could not load');
		expect(screen.queryByRole('radiogroup', { name: 'Pick one habit' })).toBeNull();
		expect(screen.getByRole('button', { name: 'Start experiment' }).hasAttribute('disabled')).toBe(
			true
		);
	});

	it('opens the form from a link with ?add and cancels the read when it closes', async () => {
		address.url = new URL('https://example.test/experiments?add');
		const fetch = vi.fn().mockReturnValue(new Promise(() => {}));
		vi.stubGlobal('fetch', fetch);
		show([experiment()]);
		expect(fetch).toHaveBeenCalledTimes(1);
		await fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
		expect(fetch.mock.calls[0][1].signal.aborted).toBe(true);
		expect(screen.getByRole('heading', { name: 'Progress' })).toBeTruthy();
	});
});

describe('a running experiment', () => {
	it('says what today is, asks for the check-in and holds the conclusion back', () => {
		show([experiment()]);
		expect(screen.getByText('Today: day with the change')).toBeTruthy();
		expect(screen.getByRole('heading', { name: 'Today’s check-in' })).toBeTruthy();
		expect(screen.getByText('Day 10 of 28 · entries 1 of 9 · ends 29 Mar 2026')).toBeTruthy();
		expect(screen.getByText(/The comparison comes after/)).toBeTruthy();
		expect(screen.queryByText(/improvement threshold/)).toBeNull();
		expect(screen.queryByRole('button', { name: 'Save decision' })).toBeNull();
	});

	it('sends the version it read, and stops only after a confirmation', async () => {
		const stopped = experiment({ version: 4, stopped_on: '2026-03-11' });
		const fetch = vi.fn().mockResolvedValue(Response.json(stopped));
		vi.stubGlobal('fetch', fetch);
		show([experiment()]);
		await fireEvent.click(screen.getByRole('button', { name: 'Stop early' }));
		expect(fetch).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByText('Stop experiment'));
		await screen.findByRole('heading', { name: 'Your decision' });
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(fetch.mock.calls[0][0]).toBe('/api/experiments/4');
		expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ stop: true, version: 3 });
		expect(screen.queryByRole('button', { name: 'Save check-in' })).toBeNull();
	});
});

describe('a finished experiment', () => {
	const done = {
		weeks: experiment().all.weeks,
		difference: 1.55,
		conclusion: 'B met the improvement threshold.',
		reason: ''
	};
	const finished = experiment({
		today: '2026-04-02',
		last_due: '2026-03-29',
		complete: true,
		all: done,
		unflagged: {
			...done,
			difference: 0.4,
			conclusion: '',
			reason: 'Week 3 has fewer than 5 entries.'
		}
	});

	it('describes the result in plain words and still takes late entries', () => {
		document.documentElement.lang = 'pl';
		show([finished]);
		expect(screen.getByText('Nowy nawyk osiągnął próg poprawy.')).toBeTruthy();
		expect(screen.getByText('+1,6 pkt')).toBeTruthy();
		expect(screen.getByText('6,5')).toBeTruthy();
		expect(screen.getByText(/Za mało wpisów w tygodniu 3/)).toBeTruthy();
		expect(screen.getByText(/nie dowód przyczyny ani diagnoza/)).toBeTruthy();
		expect(screen.getByRole('heading', { name: 'Wcześniejszy wpis' })).toBeTruthy();
	});

	it('says plainly when only one kind of day has entries', () => {
		const alone = {
			weeks: [
				{ count: 1, mean: 9 },
				...Array.from({ length: 3 }, () => ({ count: 0, mean: null }))
			],
			difference: null,
			conclusion: '',
			reason: 'Stopped early.'
		};
		show([{ ...finished, stopped_on: '2026-03-03', all: alone, unflagged: alone }]);
		expect(screen.getByText('Stopped early.')).toBeTruthy();
		expect(screen.getByText(/A comparison needs entries from both/)).toBeTruthy();
		expect(screen.queryByText('Days with the change')).toBeNull();
	});

	it('saves the decision and then locks the diary', async () => {
		const fetch = vi
			.fn()
			.mockResolvedValue(Response.json({ ...finished, version: 4, decision: 'repeat' }));
		vi.stubGlobal('fetch', fetch);
		show([finished]);
		await fireEvent.click(screen.getByRole('radio', { name: 'Repeat it' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Save decision' }));
		await screen.findByText('Your decision: Repeat it');
		expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ decision: 'repeat', version: 3 });
		expect(screen.queryByRole('button', { name: 'Save decision' })).toBeNull();
		expect(screen.queryByRole('heading', { name: 'Earlier check-in' })).toBeNull();
	});

	it('lists other experiments by name and period', () => {
		show([experiment({ id: 7 }), { ...finished, id: 4, decision: 'keep' }]);
		const other = screen.getByRole('link', { name: habits().reading });
		expect(other.getAttribute('href')).toBe('/experiments?id=4');
		expect(screen.getByText('Keep it')).toBeTruthy();
	});
});

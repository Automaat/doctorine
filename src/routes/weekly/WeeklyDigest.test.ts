import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import type { Comparison, ComparisonRequest, TrendMetric, JournalTrend } from '$lib/comparisons';
import { stubDialogs } from '$lib/testDialogs';
import WeeklyDigest from './WeeklyDigest.svelte';
import { digestPeriods } from './digest';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

beforeAll(stubDialogs);

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	sessionStorage.clear();
});

const props = { account: 11, today: '2026-03-30', end: '2026-03-30' };
const ready: Comparison = {
	id: 'clock',
	title: 'Zmiana czasu',
	contrast: 'Zmiana vs stałe przesunięcie',
	outcome: 'hrv',
	unit: 'ms',
	primary_lag: 'next',
	lag: 'next',
	exploratory: false,
	private: false,
	readiness: 'ready',
	missing: [],
	next: 'Porównaj podobne pory',
	eligible_days: 90,
	observed_days: 42,
	exposure_days: 12,
	reference_days: 30,
	independent_pairs: 5,
	pairs: [],
	difference: 0,
	uncertainty: 0.25
};
const sparse: Comparison = {
	...ready,
	id: 'training',
	title: 'Trening',
	outcome: 'energy',
	contrast: 'Więcej vs mniej dni treningowych',
	primary_lag: '2-7',
	lag: '2-7',
	readiness: 'insufficient',
	observed_days: 0,
	exposure_days: 0,
	reference_days: 0,
	independent_pairs: 0,
	missing: ['Brak obserwacji w obu grupach'],
	next: 'Sprawdź zakres',
	difference: undefined,
	uncertainty: undefined
};

function response(
	request: ComparisonRequest,
	questions: Comparison[],
	routine = 0,
	prior = questions
) {
	const previous =
		request.from === '2026-03-23'
			? { from: '2026-03-16', to: '2026-03-22' }
			: { from: '2025-09-29', to: '2025-12-28' };
	return Response.json({
		previous: {
			...previous,
			questions: prior,
			coverage: routine ? { routine: 9 } : {},
			offset_days: routine ? ['2025-11-02'] : [],
			context_days: routine ? ['2025-11-03', '2025-11-04'] : []
		},
		from: request.from,
		to: request.to,
		questions,
		plan: ['energy'],
		coverage: routine ? { routine, spontaneous: 3, unknown: 2 } : {},
		offset_days: routine ? ['2026-03-29'] : [],
		context_days: []
	});
}

function fixture(reply: (request: ComparisonRequest, n: number) => Response | Promise<Response>) {
	const requests: ComparisonRequest[] = [];
	const signals: AbortSignal[] = [];
	vi.stubGlobal(
		'fetch',
		vi.fn((url: string, init: RequestInit) => {
			expect(url).toBe('/api/journal/comparisons');
			expect(init.method).toBe('POST');
			const request = JSON.parse(String(init.body)) as ComparisonRequest;
			requests.push(request);
			signals.push(init.signal as AbortSignal);
			return reply(request, requests.length);
		})
	);
	return { ...render(WeeklyDigest, { props }), requests, signals };
}

const click = (text: string) => fireEvent.click(screen.getByText(text));

it('opens all public families on demand in readiness and catalog order, independent of magnitude', async () => {
	const { container, requests } = fixture((request) =>
		response(
			request,
			[
				sparse,
				{ ...ready, private: true, title: 'Hidden result', id: 'secret' },
				{ ...sparse, private: true, readiness: 'locked', title: 'Hidden title', id: 'hidden' },
				ready,
				{
					...ready,
					title: 'Drugi kontrast',
					contrast: 'A vs B',
					id: 'adapter',
					difference: 50
				},
				{
					...sparse,
					title: 'Dodatkowe źródło',
					id: 'other',
					readiness: 'locked',
					missing: ['Brak zgody']
				}
			],
			18,
			[{ ...ready, difference: -2, observed_days: 31 }]
		)
	);
	expect(requests).toEqual([]);
	await click('Show summary');
	await screen.findByText(/Ready comparisons · 2/);
	expect(requests).toEqual([
		{
			account_id: 11,
			from: '2025-12-29',
			to: '2026-03-29',
			question: 'all',
			include_previous: true
		}
	]);
	const summaries = [...container.querySelectorAll('summary')].map((s) => s.textContent?.trim());
	expect(summaries).toMatchObject([
		expect.stringContaining('Zmiana czasu'),
		expect.stringContaining('Drugi kontrast'),
		expect.stringContaining('Too little data'),
		expect.stringContaining('Trening'),
		expect.stringContaining('Where these numbers come from')
	]);
	expect(container.innerHTML).not.toMatch(
		/Hidden|secret|question=hidden|question=other|Dodatkowe źródło|Brak zgody/
	);
	expect(screen.getByText('Review consents')).toBeTruthy();
	expect(container.querySelector('a[href="/journal/comparisons?question=adapter"]')).toBeTruthy();
	expect(
		screen.getByText(/^days with a routine rating 18 · spontaneous 3 · unknown 2/)
	).toBeTruthy();
	expect(
		screen.getByText(
			/^difference 0 ms ± 0.25 · usable outcome windows 42 of 90 · independent pairs 5/
		)
	).toBeTruthy();
	expect(
		screen.getByText(/Before · difference −2 ms .*usable outcome windows 31 of 90/)
	).toBeTruthy();
	expect(screen.getByText(/^clock changes: 29 Mar 2026/)).toBeTruthy();
	expect(screen.getByText(/^Before · clock changes: 2 Nov 2025 .*disturbance 2/)).toBeTruthy();
	expect(screen.getByText(/Zmiana vs stałe przesunięcie → HRV · Next day/)).toBeTruthy();
	expect(screen.getByText(/Brak obserwacji w obu grupach/)).toBeTruthy();
	await click('Hide summary');
	expect(container.textContent).not.toContain('Drugi kontrast');
	expect(requests).toHaveLength(1);
});

it('keeps the existing tab pause per account and clears old results before switching users', async () => {
	sessionStorage.setItem('doctorine-plan-paused-11', '1');
	const { rerender, requests } = fixture((request) =>
		response(request, [request.account_id === 11 ? ready : sparse])
	);
	await click('Show summary');
	await screen.findByText(/Ready comparisons · 1/);
	await click('Resume');
	expect(sessionStorage.getItem('doctorine-plan-paused-11')).toBeNull();
	await click('Pause');
	expect(sessionStorage.getItem('doctorine-plan-paused-11')).toBe('1');
	expect(screen.queryByText('Open journal')).toBeNull();
	await rerender({ ...props, account: 12 });
	expect(screen.queryByText(/Ready comparisons/)).toBeNull();
	expect(requests).toHaveLength(1);
	await click('Show summary');
	await screen.findByText('Too little data');
	expect(screen.getByText('Open journal')).toBeTruthy();
	expect(screen.queryByText(/difference 0 ms/)).toBeNull();
	expect(requests.map((r) => r.account_id)).toEqual([11, 12]);
});

it('retries a sparse week once without backfilling gaps or duplicating results', async () => {
	const { requests, container } = fixture((r, n) =>
		n === 1 ? new Response(null, { status: 503 }) : response(r, [sparse])
	);
	await fireEvent.change(screen.getByLabelText('Period'), { target: { value: '1' } });
	await click('Show summary');
	await screen.findByRole('alert');
	await click('Try again');
	await screen.findByText('Too little data');
	expect(requests.map(({ from, to }) => [from, to])).toEqual([
		['2026-03-23', '2026-03-29'],
		['2026-03-23', '2026-03-29']
	]);
	expect(screen.getAllByText('Trening', { selector: 'summary *' })).toHaveLength(1);
	expect(screen.getByText(/^days with a routine rating 0/)).toBeTruthy();
	await fireEvent.change(screen.getByLabelText('Period'), { target: { value: '4' } });
	expect(container.querySelectorAll('summary')).toHaveLength(0);
	expect(requests).toHaveLength(2);
});

it('rejects a partial response without falling back to separate reads', async () => {
	const { requests } = fixture((r) =>
		Response.json({
			from: r.from,
			to: r.to,
			questions: [ready],
			coverage: {},
			offset_days: [],
			context_days: []
		})
	);
	await click('Show summary');
	await screen.findByRole('alert');
	expect(requests).toHaveLength(1);
	expect(screen.queryByText(/difference 0 ms/)).toBeNull();
});

it('does not show previously available evidence after withdrawal', async () => {
	const { container } = fixture((r) => response(r, [], 19, [ready]));
	await click('Show summary');
	await screen.findByText(/need your consent/);
	expect(container.textContent).not.toMatch(
		/Before|routine rating|difference 0 ms|Zmiana czasu|Brak zgody/
	);
});

it('cancels a pending read and ignores a late response even if the request completes', async () => {
	const pending = Promise.withResolvers<Response>();
	const { requests, signals } = fixture((r, n) =>
		n === 1 ? pending.promise : response(r, [sparse])
	);
	await click('Show summary');
	await waitFor(() => expect(requests).toHaveLength(1));
	await click('Hide summary');
	expect(signals[0].aborted).toBe(true);
	await click('Show summary');
	await screen.findByText('Too little data');
	pending.resolve(response(requests[0], [ready]));
	await new Promise((resolve) => setTimeout(resolve, 0));
	expect(screen.queryByText(/Ready comparisons/)).toBeNull();
	await fireEvent(window, new Event('pagehide'));
	expect(screen.queryByText('Too little data')).toBeNull();
	expect(requests).toHaveLength(2);
});

it('keeps matching weekdays across a clock change and a skipped week', () => {
	expect(digestPeriods('2026-10-25', '2026-11-09', 1)).toEqual({
		current: { from: '2026-10-19', to: '2026-10-25' },
		previous: { from: '2026-10-12', to: '2026-10-18' }
	});
});

it('reads in Polish by default and prints server texts in the reader’s language', async () => {
	document.documentElement.lang = 'pl';
	const question = {
		...ready,
		title: 'Zmiana czasu i HRV',
		next: 'Kontynuuj w porównywalnych porach'
	};
	fixture((r) => response(r, [question], 4));
	await click('Pokaż podsumowanie');
	await screen.findByText('Gotowe porównania · 1');
	expect(screen.getByText('Zmiana czasu i HRV', { selector: 'summary *' })).toBeTruthy();
	expect(screen.getByText('Kontynuuj w porównywalnych porach')).toBeTruthy();
	cleanup();
	document.documentElement.lang = 'en';
	fixture((r) => response(r, [question], 4));
	await click('Show summary');
	await screen.findByText('Clock changes and HRV', { selector: 'summary *' });
	expect(screen.getByText('Keep going at comparable times')).toBeTruthy();
});

it('keeps new outcomes separate across periods with different ready metrics', async () => {
	const base: TrendMetric = {
		id: 'energy',
		window: 'four_hours',
		unit: 'pkt',
		days: 91,
		excluded: 1,
		exposure: 8,
		reference: 10,
		exposure_observed: 0,
		reference_observed: 0,
		readiness: 'insufficient',
		pairs: []
	};
	function available(metric: TrendMetric, delta: number): TrendMetric {
		return {
			...metric,
			readiness: 'ready',
			difference: delta,
			uncertainty: 0,
			exposure_observed: 6,
			reference_observed: 6,
			pairs: [1, 3, 5, 7].map((n) => ({
				first: '2026-01-0' + n,
				second: '2026-02-0' + n,
				value: delta,
				reference: 0
			}))
		};
	}
	const other = { ...base, id: 'uneasy', unit: 'pp' };
	function question(metrics: TrendMetric[]): Comparison {
		const trend: JournalTrend = {
			metrics,
			spontaneous: 0,
			bored: 0,
			bored_known: 0,
			sleepy: 0,
			sleepy_known: 0,
			unknown_dose: 0,
			racing: 0,
			impulsive: 0
		};
		return {
			...sparse,
			id: 'yawn_context',
			title: 'Ziewanie i kofeina',
			contrast: 'Znudzenie, senność i zapisana dawka kofeiny',
			outcome: 'trend',
			readiness: 'ready',
			trend
		};
	}
	const current = question([available(base, 0), other, { ...base, id: 'yawned', unit: 'pp' }]);
	const previous = question([
		available(other, 25),
		base,
		available({ ...base, id: 'yawned', unit: 'pp', window: 'next' }, 90)
	]);
	fixture((req) => response(req, [current], 0, [previous]));
	await click('Show summary');
	await screen.findByText('Yawning and caffeine');
	await click('Yawning and caffeine');
	const energy = screen.getByText(/Energy within 4 hours/, { selector: 'h4' }).parentElement;
	expect(energy?.textContent).toContain('standard error');
	expect(energy?.textContent).toContain('Before · Too little data');
	const uneasy = screen.getByText(/Unease within 4 hours/).parentElement;
	expect(uneasy?.textContent).toContain('Too little data');
	expect(uneasy?.textContent).toContain('25 pp');
	expect(screen.getByText(/Yawning within 4 hours/).parentElement?.textContent).not.toContain(
		'90 pp'
	);
	expect(screen.queryByText(/independent pairs 0/)).toBeNull();
});

it('selects by pair count, keeps zero and opens the exact evidence without another read', async () => {
	const scroll = vi.fn();

	const { requests } = fixture((req) =>
		response(req, [
			{ ...ready, id: 'large', title: 'Large', difference: 99, independent_pairs: 4 },
			{ ...ready, id: 'unknown', title: 'Unknown', uncertainty: undefined, independent_pairs: 400 },
			{ ...ready, id: 'second', title: 'Second', independent_pairs: 6 },
			{ ...ready, id: 'third', title: 'Third', independent_pairs: 5 },
			{ ...ready, id: 'first', title: 'First', independent_pairs: 7 }
		])
	);
	await click('Show summary');
	const list = await screen.findByRole('region', { name: 'Observations from this period' });
	expect([...list.querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual([
		'Inspect evidence · First',
		'Inspect evidence · Second',
		'Inspect evidence · Third'
	]);
	expect(list.textContent).toContain('difference 0 ms ± 0.25');
	const details = document.getElementById('evidence-first') as HTMLDetailsElement;
	details.scrollIntoView = scroll;
	await click('Inspect evidence · First');
	expect(details.open).toBe(true);
	expect(document.activeElement).toBe(details.querySelector('summary'));
	expect(scroll).toHaveBeenCalledOnce();
	expect(requests).toHaveLength(1);
});

it('keeps shortcut reads on the guarded endpoint after access is revoked', async () => {
	const fetch = vi
		.fn()
		.mockImplementationOnce((_url, init) => response(JSON.parse(init.body), [ready]))
		.mockResolvedValueOnce(Response.json({ detail: 'Consent required' }, { status: 403 }));
	vi.stubGlobal('fetch', fetch);
	render(WeeklyDigest, { props: { ...props, shortcut: true } });
	expect(fetch).not.toHaveBeenCalled();
	await click('Show summary');
	await screen.findByText('Observations from this period');
	await click('Hide summary');
	await click('Show summary');
	expect((await screen.findByRole('alert')).textContent).toMatch(/Access denied/);
	expect(screen.queryByText('Observations from this period')).toBeNull();
	expect(fetch.mock.calls.map(([url]) => url)).toEqual([
		'/api/journal/telegram/weekly',
		'/api/journal/telegram/weekly'
	]);
});

it('distinguishes unclassified days from groups without usable outcomes', async () => {
	const engagement = { ...sparse, id: 'engagement', title: 'Absorption', outcome: 'energy' };
	const { container } = fixture((req) =>
		response(req, [engagement, { ...sparse, reference_days: 3 }], 91)
	);
	await click('Show summary');
	await screen.findByText('Too little data');
	const message = 'No usable outcome in either group.';
	const unclassified = screen.getByText('Absorption').closest('details');
	expect(unclassified?.textContent).not.toContain('No outcome recorded');
	expect(unclassified?.textContent).not.toContain(message);
	expect(screen.getByText('Trening').closest('details')?.textContent).toContain(message);
	expect(container.textContent).toContain('days with a routine rating 91');
});

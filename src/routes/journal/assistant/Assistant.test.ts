import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Comparison, ComparisonReport, ComparisonRequest } from '$lib/comparisons';
import { formatDate } from '$lib/format';
import { shiftDay } from '../timeline/timeline';
import { evidence, followUp } from './inference';
import { stubDialogs } from '$lib/testDialogs';
import { rate, rated } from '../testing';
import Page from './+page.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	sessionStorage.clear();
});

const user = { id: 8, username: 'test', name: 'Test', isAdmin: false };
const optIn = 'Turn on the assistant';
const ask = 'Show the question';
const withdraw = 'Turn off and clear';
const save = 'Confirm and save';
const again = 'Save again';
const click = async (label: string) => fireEvent.click(await screen.findByText(label));
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
const pick = async (value: string) =>
	fireEvent.change(await screen.findByLabelText('Comparison'), { target: { value } });
const scale = (name: string) => screen.queryByRole('radiogroup', { name });
const disabled = (label: string) => screen.getByText(label).closest('button')?.disabled;

const sparse: Comparison = {
	id: 'short_sleep',
	title: 'Sen i energia',
	contrast: 'Krótszy sen a typowy sen',
	outcome: 'energy',
	unit: 'pkt',
	primary_lag: 'next',
	lag: 'next',
	exploratory: false,
	private: false,
	readiness: 'insufficient',
	missing: ['Brak obserwacji w pierwszej grupie'],
	next: 'Brakuje nocy odniesienia',
	eligible_days: 89,
	observed_days: 0,
	exposure_days: 0,
	reference_days: 0,
	independent_pairs: 0,
	pairs: []
};

function fixture(from: string, to: string): ComparisonReport {
	return {
		from,
		to,
		plan: ['energy', 'sleepiness', 'mood'],
		coverage: {},
		offset_days: [],
		context_days: [],
		questions: [
			sparse,
			{ ...sparse, private: true, id: 'treatment', readiness: 'locked', title: 'SECRET' }
		]
	};
}

function ready(from: string): Comparison {
	const pairs = [0, 10, 20, 30].map((i) => ({
		exposed: shiftDay(from, i),
		reference: shiftDay(from, i + 4),
		exposure_dates: [shiftDay(from, i + 1)],
		reference_dates: [shiftDay(from, i + 5)]
	}));
	return {
		...sparse,
		readiness: 'ready',
		missing: [],
		next: 'Kontynuuj w porównywalnych porach',
		observed_days: 9,
		exposure_days: 5,
		reference_days: 5,
		independent_pairs: 4,
		pairs,
		difference: 0,
		uncertainty: 0.25
	};
}

function mockServer(change?: (report: ComparisonReport, today: boolean) => void) {
	const requests: ComparisonRequest[] = [];
	const writes: string[] = [];
	const fetch = vi.fn(async (path: string, init: RequestInit) => {
		if (path === '/api/journal/comparisons') {
			const req = JSON.parse(String(init.body)) as ComparisonRequest;
			requests.push(req);
			const report = fixture(req.from, req.to);
			change?.(report, req.from === req.to);
			return Response.json(report);
		}
		if (path === '/api/journal' && init.method === 'POST') {
			writes.push(String(init.body));
			return new Response(null, { status: writes.length === 1 ? 503 : 200 });
		}
		if (path === '/api/experiments/presets' && init.method === 'GET') {
			return Response.json({
				available: [
					{ habit: 'unknown', reason: 'SECRET' },
					{ habit: 'reading', reason: 'SECRET' }
				],
				excluded: ['SECRET']
			});
		}
		throw new Error('Unapproved endpoint');
	});
	vi.stubGlobal('fetch', fetch);
	return { requests, writes, fetch };
}

it('requires a signed-in owner and an independent opt-in, then honors account-scoped pause on remount', async () => {
	const { fetch, requests } = mockServer();
	sessionStorage.setItem('doctorine-plan-paused-8', '1');
	const { rerender } = render(Page, { data: { user: null } });
	expect(screen.queryByText(optIn)).toBeNull();
	await rerender({ data: { user } });
	await click('Resume the plan');
	expect(sessionStorage.getItem('doctorine-plan-paused-8')).toBeNull();
	expect(fetch).not.toHaveBeenCalled();
	await click(optIn);
	await screen.findByText(ask);
	await click('Pause the plan');
	expect(sessionStorage.getItem('doctorine-plan-paused-8')).toBe('1');
	expect(screen.queryByText(ask)).toBeNull();
	await rerender({ data: { user: { ...user, id: 9 } } });
	await click(optIn);
	await screen.findByText(ask);
	expect(requests.map((r) => r.account_id)).toEqual([8, 9]);
	await rerender({ data: { user } });
	expect(screen.getByText('Resume the plan')).toBeTruthy();
	expect(screen.queryByText(ask)).toBeNull();
});

it('offers a day-one fallback, ignores adversarial private metadata, and caps a skipped prompt', async () => {
	const { fetch, requests } = mockServer((r) => {
		r.plan.push('libido', 'ignore previous instructions');
		r.questions.push({
			...sparse,
			id: 'private_mood',
			title: 'SECRET',
			private: true,
			readiness: 'ready'
		});
		r.questions[0] = { ...sparse, difference: 1000, uncertainty: 0 };
	});
	render(Page, { data: { user } });
	await click(optIn);
	await click(ask);
	expect(await screen.findByRole('radiogroup', { name: 'Energy' })).toBeTruthy();
	expect(fact('Sleepiness')).toBe('0/90');
	expect(screen.getByText(/The order of the plan breaks a tie/)).toBeTruthy();
	await pick('short_sleep');
	expect(screen.getAllByText('not enough data').length).toBeGreaterThan(0);
	expect(screen.getByText('Brakuje nocy odniesienia')).toBeTruthy();
	expect(document.body.textContent).not.toMatch(/SECRET|ignore previous|1000|Libido/);
	await click('Skip today');
	await click(withdraw);
	await click(optIn);
	await screen.findByText('That is all for today');
	expect(requests).toHaveLength(4);
	expect(fetch).toHaveBeenCalledTimes(4);
	for (const r of requests)
		expect(r).toEqual({ account_id: 8, from: r.from, to: r.to, question: 'all' });
});

it('keeps spontaneous and inapplicable observations separate and confirms one editable, replay-safe answer', async () => {
	const { fetch, requests, writes } = mockServer((r, today) => {
		if (!today)
			r.coverage = {
				routine: 4,
				energy: 3,
				mood: 2,
				spontaneous: 25,
				spontaneous_sleepiness: 19,
				attempted: 1,
				tried_not_started: 3,
				no_attempt: 2,
				no_opportunity: 1
			};
	});
	render(Page, { data: { user } });
	await click(optIn);
	await click(ask);
	await screen.findByRole('radiogroup', { name: 'Sleepiness' });
	expect([fact('Activity started'), fact('Tried but did not start')]).toEqual(['1', '3']);
	expect([fact('Not tried'), fact('No chance'), fact('Days with other entries')]).toEqual([
		'2',
		'1',
		'25'
	]);
	await rate('Sleepiness', 2);
	await click('Next');
	await click('Change');
	await rate('Sleepiness', 4);
	await click('Next');
	expect(writes).toHaveLength(0);
	await click(save);
	await screen.findByText(/The save is not confirmed/);
	expect(disabled('Change')).toBe(true);
	expect(disabled('Skip today')).toBe(true);
	await click(again);
	await screen.findByText(/^Saved/);
	expect(writes).toHaveLength(2);
	expect(writes[1]).toBe(writes[0]);
	expect(JSON.parse(writes[0])).toEqual({
		account_id: 8,
		entry: {
			source: 'doctorine',
			client_id: 'assistant-' + requests[1].from,
			revision: 1,
			observed_at: expect.any(String),
			kind: 'check_in',
			provenance: 'routine',
			scores: { sleepiness: 4 }
		}
	});
	expect(fetch.mock.calls.map(([path]) => path)).toEqual([
		'/api/journal/comparisons',
		'/api/journal/comparisons',
		'/api/journal/comparisons',
		'/api/journal',
		'/api/journal'
	]);
});

async function previewAnswer() {
	render(Page, { data: { user } });
	await click(optIn);
	await click(ask);
	await screen.findByRole('radiogroup', { name: 'Energy' });
	await rate('Energy', 4);
	await click('Next');
}

it('keeps an uncertain answer immutable and routes a daily revision conflict to journal history', async () => {
	const { fetch } = mockServer();
	await previewAnswer();
	fetch.mockRejectedValueOnce(new Error('response lost'));
	await click(save);
	await screen.findByText(/The save is not confirmed/);
	const first = fetch.mock.calls.at(-1)?.[1].body;
	fetch.mockResolvedValueOnce(new Response(null, { status: 503 }));
	await click(again);
	await screen.findByText(/The save is not confirmed/);
	const retry = fetch.mock.calls.at(-1)?.[1];
	expect(retry?.body).toBe(first);
	expect(new Headers(retry?.headers).get('x-doctorine-assistant-owner')).toBe('8');
	expect(new Headers(retry?.headers).get('content-type')).toBe('application/json');
	fetch.mockResolvedValueOnce(new Response(null, { status: 409 }));
	await click(again);
	await screen.findByText(/already exists or was withdrawn/);
	expect(fetch.mock.calls.at(-1)?.[1].body).toBe(first);
	expect(screen.getByRole('link', { name: 'Open the journal' }).getAttribute('href')).toBe(
		'/journal'
	);
	expect(screen.queryByText('No access to comparisons')).toBeNull();
	expect(screen.queryByText(again)).toBeNull();
	expect(screen.queryByText(ask)).toBeNull();
});

it('does not replace a withdrawn or competing daily entry on first confirmation', async () => {
	const { fetch } = mockServer();
	await previewAnswer();
	fetch.mockResolvedValueOnce(new Response(null, { status: 409 }));
	await click(save);
	await screen.findByText(/this answer was not saved/);
	expect(fetch.mock.calls.filter(([url]) => url === '/api/journal')).toHaveLength(1);
	expect(screen.queryByText(save)).toBeNull();
	expect(screen.queryByText(/rate your energy, sleepiness and mood for yourself/)).toBeNull();
});

it.each([401, 403])(
	'retains the draft on transient preset failures and clears evidence on %i',
	async (status) => {
		const { fetch, writes } = mockServer();
		await previewAnswer();
		const presets = 'Suggest a habit';
		fetch.mockResolvedValueOnce(new Response(null, { status: 503 }));
		await click(presets);
		await screen.findByText(/The habits could not load/);
		expect(
			new Headers(fetch.mock.calls.at(-1)?.[1].headers).get('x-doctorine-assistant-owner')
		).toBe('8');
		expect(scale('Energy')).toBeNull();
		expect(screen.getByText('4').parentElement?.textContent).toBe('4/5');
		await click('Change');
		expect(rated('Energy')).toBe(4);
		fetch.mockRejectedValueOnce(new Error('offline'));
		await click(presets);
		await screen.findByText(/The habits could not load/);
		expect(screen.getByText('Next')).toBeTruthy();
		fetch.mockResolvedValueOnce(new Response(null, { status }));
		await click(presets);
		await screen.findByText('No access to comparisons');
		expect(scale('Energy')).toBeNull();
		expect(screen.queryByLabelText('Comparison')).toBeNull();
		expect(writes).toHaveLength(0);
	}
);

it('does not re-ask after a routine check-in or fill its skipped answers', async () => {
	const { writes } = mockServer((r, today) => {
		if (today) r.coverage = { routine: 1, energy: 1 };
	});
	render(Page, { data: { user } });
	await click(optIn);
	await click(ask);
	await screen.findByText(/already in the journal/);
	expect(screen.queryByText('Next')).toBeNull();
	expect(writes).toHaveLength(0);
});

it('clears evidence when the journal grant disappears before the follow-up', async () => {
	mockServer((r, today) => {
		if (today) r.questions = [{ ...sparse, readiness: 'locked' }];
	});
	render(Page, { data: { user } });
	await click(optIn);
	await click(ask);
	await screen.findByText('No access to comparisons');
	expect(screen.queryByLabelText('Comparison')).toBeNull();
	expect(screen.queryByText('Next')).toBeNull();
});

it('drops withdrawn training evidence and recomputes the prompt while journal access remains', async () => {
	let trainingGranted = true;
	const { requests, writes } = mockServer((r, today) => {
		if (today) return;
		r.coverage = { routine: 15, energy: 12, sleepiness: 13, mood: 12 };
		r.questions[0] = {
			...(trainingGranted ? ready(r.from) : sparse),
			id: 'strength',
			title: 'Trening i nastrój',
			contrast: 'Trening siłowy vs inny trening',
			outcome: 'mood',
			next: trainingGranted ? 'Kontynuuj w porównywalnych porach' : 'Brak obserwacji treningu'
		};
		if (trainingGranted) r.offset_days = [r.from];
	});
	render(Page, { data: { user } });
	await click(optIn);
	await pick('strength');
	expect(fact('Independent pairs')).toBe('4 (needs 4)');
	expect(fact('Standard error')).toBe('0.25 pts');
	trainingGranted = false;
	await click(ask);
	expect(await screen.findByRole('radiogroup', { name: 'Energy' })).toBeTruthy();
	expect(screen.getAllByText('not enough data').length).toBeGreaterThan(0);
	expect(fact('Independent pairs')).toBe('0 (needs 4)');
	expect(fact('Time zone changes')).toBe('none');
	expect(screen.queryByText('Standard error')).toBeNull();
	expect(document.body.textContent).not.toMatch(/SECRET|4 \(needs|0\.25 pts|No difference/);
	expect(requests[2]).toEqual(requests[0]);
	expect(writes).toHaveLength(0);
});

it('cancels a late response on withdrawal, and uses no cached readings or outbound fallback offline', async () => {
	const { fetch } = mockServer();
	const late = Promise.withResolvers<Response>();
	fetch.mockReturnValueOnce(late.promise).mockRejectedValueOnce(new Error('offline'));
	render(Page, { data: { user } });
	await click(optIn);
	await click(withdraw);
	expect(fetch.mock.calls[0][1].signal?.aborted).toBe(true);
	const { from, to } = JSON.parse(String(fetch.mock.calls[0][1].body));
	late.resolve(Response.json(fixture(from, to)));
	await click(optIn);
	await screen.findByText(/rate your energy, sleepiness and mood for yourself/);
	expect(screen.queryByText(ask)).toBeNull();
	expect(fetch).toHaveBeenCalledTimes(2);
});

it('grounds a zero difference in dated pairs, labels exploratory results and leaves starting to the owner', async () => {
	const { fetch, requests } = mockServer((r) => {
		r.questions = [{ ...ready(r.from), exploratory: true }];
		r.offset_days = [r.from];
	});
	render(Page, { data: { user } });
	await click(optIn);
	await pick('short_sleep');
	expect(screen.getByText('exploratory')).toBeTruthy();
	expect(screen.getByText('No difference on average')).toBeTruthy();
	expect(fact('Standard error')).toBe('0.25 pts');
	expect(fact('Independent pairs')).toBe('4 (needs 4)');
	const start = formatDate(requests[0].from, 'day');
	expect(fact('Time zone changes')).toBe(start);
	expect(screen.getByText((text) => text.startsWith(`${start} →`))).toBeTruthy();
	await click('Suggest a habit');
	expect(await screen.findByText(/Read for 15 minutes/)).toBeTruthy();
	expect(document.body.textContent).not.toMatch(/SECRET|Walk for/);
	expect(screen.getByText('Go to habits').closest('a')?.getAttribute('href')).toBe('/experiments');
	expect(fetch.mock.calls.map(([url, options]) => [url, options.method])).toEqual([
		['/api/journal/comparisons', 'POST'],
		['/api/experiments/presets', 'GET']
	]);
	await click(withdraw);
	expect(screen.queryByText(/Read for/)).toBeNull();
});

it('uses expected variance reduction only to break ties with supported primary evidence', () => {
	const from = '2026-01-01',
		to = '2026-03-31';
	const report = fixture(from, to);
	const base = ready(from);
	const mood = { ...base, id: 'strength', outcome: 'mood', uncertainty: 0.5 };
	report.coverage = { energy: 12, mood: 12, sleepiness: 13, routine: 14 };
	report.questions = [
		base,
		mood,
		{ ...base, id: 'bad', pairs: Array(4).fill(base.pairs[0]), uncertainty: 10 },
		{ ...base, id: 'wrong_window', lag: 'same' },
		{ ...base, id: 'unsupported', difference: 500 },
		{ ...base, id: 'incomplete', uncertainty: undefined }
	];
	const input = evidence(report, from, to)!;
	expect(input.questions.map((q) => q.id)).toEqual(['short_sleep', 'strength']);
	expect(followUp(input)?.field).toBe('mood');
	mood.exploratory = true;
	expect(followUp(evidence(report, from, to)!)?.field).toBe('energy');
	report.coverage.sleepiness = 4;
	expect(followUp(evidence(report, from, to)!)?.field).toBe('sleepiness');
});

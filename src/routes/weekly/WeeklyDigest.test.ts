import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import type { Comparison, ComparisonRequest } from '$lib/comparisons';
import WeeklyDigest from './WeeklyDigest.svelte';
import { digestPeriods } from './digest';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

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
	await click('Pokaż podsumowanie');
	await screen.findByText(/Gotowe · 2/);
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
		expect.stringContaining('Trening')
	]);
	expect(container.innerHTML).not.toMatch(
		/Hidden|secret|question=hidden|question=other|Dodatkowe źródło|Brak zgody/
	);
	expect(screen.getByText('Sprawdź zgody w dzienniku')).toBeTruthy();
	expect(container.querySelector('a[href="/journal/comparisons?question=adapter"]')).toBeTruthy();
	expect(
		screen.getByText(/Dni rutynowe 18 · Spontaniczne 3 · Nieznane pochodzenie 2/)
	).toBeTruthy();
	expect(
		screen.getByText(
			/Różnica 0 ms · Błąd standardowy 0,25 ms · Pokrycie 42\/90 · Niezależne pary 5/
		)
	).toBeTruthy();
	expect(screen.getByText(/Poprzednio · Różnica -2 ms .*Pokrycie 31\/90/)).toBeTruthy();
	expect(screen.getByText(/Wybrany okres · Zmiany przesunięcia UTC — 2026-03-29/)).toBeTruthy();
	expect(
		screen.getByText(/Poprzednio · Zmiany przesunięcia UTC — 2025-11-02 .*zakłóceniami 2/)
	).toBeTruthy();
	expect(screen.getByText(/Zmiana vs stałe przesunięcie → HRV · Następny dzień/)).toBeTruthy();
	expect(screen.getByText(/Brak obserwacji w obu grupach/)).toBeTruthy();
	await click('Wyłącz podsumowanie');
	expect(container.textContent).not.toContain('Drugi kontrast');
	expect(requests).toHaveLength(1);
});

it('keeps the existing tab pause per account and clears old results before switching users', async () => {
	sessionStorage.setItem('doctorine-plan-paused-11', '1');
	const { rerender, requests } = fixture((request) =>
		response(request, [request.account_id === 11 ? ready : sparse])
	);
	await click('Pokaż podsumowanie');
	await screen.findByText(/Gotowe · 1/);
	await click('Wznów plan');
	expect(sessionStorage.getItem('doctorine-plan-paused-11')).toBeNull();
	await click('Wstrzymaj plan');
	expect(sessionStorage.getItem('doctorine-plan-paused-11')).toBe('1');
	expect(screen.queryByText('Otwórz dziennik')).toBeNull();
	await rerender({ ...props, account: 12 });
	expect(screen.queryByText(/Gotowe/)).toBeNull();
	expect(requests).toHaveLength(1);
	await click('Pokaż podsumowanie');
	await screen.findByText(/za mało danych · 1/);
	expect(screen.getByText('Otwórz dziennik')).toBeTruthy();
	expect(screen.queryByText(/Różnica 0 ms/)).toBeNull();
	expect(requests.map((r) => r.account_id)).toEqual([11, 12]);
});

it('retries a sparse week once without backfilling gaps or duplicating results', async () => {
	const { requests, container } = fixture((r, n) =>
		n === 1 ? new Response(null, { status: 503 }) : response(r, [sparse])
	);
	await fireEvent.change(screen.getByLabelText('Pełne tygodnie'), { target: { value: '1' } });
	await click('Pokaż podsumowanie');
	await screen.findByRole('alert');
	await click('Spróbuj ponownie');
	await screen.findByText(/za mało danych · 1/);
	expect(requests.map(({ from, to }) => [from, to])).toEqual([
		['2026-03-23', '2026-03-29'],
		['2026-03-23', '2026-03-29']
	]);
	expect(container.querySelectorAll('summary')).toHaveLength(1);
	expect(screen.getByText(/^Dni rutynowe 0/)).toBeTruthy();
	await fireEvent.change(screen.getByLabelText('Pełne tygodnie'), { target: { value: '4' } });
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
	await click('Pokaż podsumowanie');
	await screen.findByRole('alert');
	expect(requests).toHaveLength(1);
	expect(screen.queryByText(/Różnica 0 ms/)).toBeNull();
});

it('does not show previously available evidence after withdrawal', async () => {
	const { container } = fixture((r) => response(r, [], 19, [ready]));
	await click('Pokaż podsumowanie');
	await screen.findByText(/Wymaga zgody/);
	expect(container.textContent).not.toMatch(
		/Poprzednio|Dni rutynowe|Różnica 0 ms|Zmiana czasu|Brak zgody/
	);
});

it('cancels a pending read and ignores a late response even if the request completes', async () => {
	const pending = Promise.withResolvers<Response>();
	const { requests, signals } = fixture((r, n) =>
		n === 1 ? pending.promise : response(r, [sparse])
	);
	await click('Pokaż podsumowanie');
	await waitFor(() => expect(requests).toHaveLength(1));
	await click('Wyłącz podsumowanie');
	expect(signals[0].aborted).toBe(true);
	await click('Pokaż podsumowanie');
	await screen.findByText(/za mało danych · 1/);
	pending.resolve(response(requests[0], [ready]));
	await new Promise((resolve) => setTimeout(resolve, 0));
	expect(screen.queryByText(/Gotowe/)).toBeNull();
	await fireEvent(window, new Event('pagehide'));
	expect(screen.queryByText(/za mało danych/)).toBeNull();
	expect(requests).toHaveLength(2);
});

it('keeps matching weekdays across a clock change and a skipped week', () => {
	expect(digestPeriods('2026-10-25', '2026-11-09', 1)).toEqual({
		current: { from: '2026-10-19', to: '2026-10-25' },
		previous: { from: '2026-10-12', to: '2026-10-18' }
	});
});

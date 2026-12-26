import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Comparison, ComparisonRequest } from '$lib/comparisons';
import { stubDialogs } from '$lib/testDialogs';
import Report from './Report.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	sessionStorage.clear();
});

function fixture(failFirst = false, more: Partial<Comparison>[] = [], initial = 'treatment') {
	const calls: ComparisonRequest[] = [];
	vi.stubGlobal(
		'fetch',
		vi.fn(async (_url: string, options: RequestInit) => {
			const request = JSON.parse(String(options.body)) as ComparisonRequest;
			calls.push(request);
			if (failFirst && calls.length === 1) return new Response(null, { status: 503 });
			const base = {
				title: 'Porównanie energii',
				id: 'sleep',
				private: false,
				contrast: 'Dwa okresy',
				outcome: 'energy',
				unit: 'pkt',
				primary_lag: 'next',
				lag: 'next',
				readiness: 'insufficient',
				missing: [],
				next: 'Zapisz energię',
				eligible_days: 10,
				observed_days: 0,
				independent_pairs: 0,
				exposure_days: 0,
				reference_days: 0,
				pairs: []
			};
			const sensitive = {
				...base,
				id: 'treatment',
				title: 'Prywatna data',
				private: true,
				readiness: 'locked',
				next: 'Wybierz osobno'
			};
			return new Response(
				JSON.stringify({
					from: request.from,
					to: request.to,
					coverage: { attempted: 4, tried_not_started: 3, no_attempt: 1, no_opportunity: 2 },
					plan: ['energy'],
					offset_days: [],
					context_days: [],
					questions: request.private
						? [{ ...sensitive, readiness: 'insufficient', next: 'Opis prywatny' }]
						: [base, ...more.map((q) => ({ ...base, ...q })), sensitive]
				})
			);
		})
	);
	render(Report, { props: { account: 11, initial } });
	return calls;
}

const button = (name: string) => screen.getByRole('button', { name });

it('preserves selected lag and pattern when retrying the first report', async () => {
	const calls = fixture(true);
	await screen.findByText('The data could not load');
	await fireEvent.change(screen.getByLabelText('When the outcome counts'), {
		target: { value: '8-14' }
	});
	await fireEvent.change(screen.getByLabelText('Days in the first group'), {
		target: { value: 'run' }
	});
	await fireEvent.click(button('Show results'));
	await screen.findByText('What is still missing');
	expect(calls[1]).toMatchObject({ question: 'all', lag: '8-14', pattern: 'run' });
	expect(calls[1].private).toBeUndefined();
});

it('opens all questions without private access, and pauses the plan independently', async () => {
	const calls = fixture();
	expect(await screen.findByText('What is still missing')).toBeTruthy();
	expect(screen.getByText('0 of 4 pairs')).toBeTruthy();
	expect(screen.getByText('Private, Prywatna data')).toBeTruthy();
	expect(screen.queryByText('Need consent')).toBeNull();
	expect(
		screen.getByText(/started 4, tried but did not start 3, not tried 1, no chance 2/)
	).toBeTruthy();
	expect(calls[0]).toMatchObject({ account_id: 11, question: 'all' });
	expect(calls[0].private).toBeUndefined();
	await fireEvent.click(button('Pause the plan'));
	expect(sessionStorage.getItem('doctorine-plan-paused-11')).toBe('1');
	expect(screen.queryByText('Open the journal')).toBeNull();
	await fireEvent.click(button('Resume the plan'));
	expect(sessionStorage.getItem('doctorine-plan-paused-11')).toBeNull();
	expect(screen.getByText('Open the journal')).toBeTruthy();
	expect(calls).toHaveLength(1);
});

it('leads with ready questions, groups the rest by need and folds locked ones into a line', async () => {
	const coverage = { source: 'work', zero: 0, missing: 90, excluded: 0, offset_changes: 0 };
	fixture(false, [
		{ id: 'rest', title: 'Wolne', readiness: 'ready', difference: -0.357, uncertainty: 0.2694 },
		{ id: 'again', title: 'Czytanie' },
		{
			id: 'work',
			title: 'Praca i energia',
			source_coverage: { ...coverage, complete: 0, partial: 0 }
		},
		{
			id: 'half',
			title: 'Muzyka',
			next: 'Sprawdź dostępność obserwacji w obu grupach',
			source_coverage: { ...coverage, complete: 0, partial: 2 }
		},
		{ id: 'locked', title: 'Kalendarz', readiness: 'locked' }
	]);
	expect((await screen.findByText('Ready')).closest('section')?.textContent).toMatch(
		/Days off.*−0\.36\s*pts.*Energy, next day.*Lower on average in the first group/s
	);
	const missing = screen.getByText('What is still missing').closest('section');
	const groups = [...(missing?.querySelectorAll('.sui-disclosure-label') ?? [])]
		.map((label) => label.textContent)
		.filter((label) => label !== 'Details');
	expect(groups).toEqual(['Zapisz energię', 'Both groups lack days', 'Connect a data source']);
	expect(screen.getByText('Connect a data source, Work and energy')).toBeTruthy();
	expect(screen.getByText('Need consent, Kalendarz')).toBeTruthy();
	expect(document.body.textContent).not.toMatch(/\d{4}-\d{2}-\d{2}/);
});

it('invites to the journal when every question is locked', async () => {
	vi.stubGlobal(
		'fetch',
		vi.fn(async (_url: string, options: RequestInit) => {
			const { from, to } = JSON.parse(String(options.body)) as ComparisonRequest;
			const question = { id: 'a', title: 'Czytanie', private: false, readiness: 'locked' };
			return Response.json({
				from,
				to,
				coverage: {},
				plan: [],
				offset_days: [],
				context_days: [],
				questions: [question]
			});
		})
	);
	render(Report, { props: { account: 11 } });
	await screen.findByText('Comparisons need the journal');
	expect(screen.getByRole('link', { name: 'Go to the journal' }).getAttribute('href')).toBe(
		'/journal'
	);
	expect(screen.queryByText('Ready')).toBeNull();
});

it('opens one public question from its link and returns to all', async () => {
	const calls = fixture(false, [], 'sleep');
	await screen.findByText('Chosen comparison');
	expect(screen.getByText('not enough data')).toBeTruthy();
	await fireEvent.click(button('Show all'));
	await screen.findByText('What is still missing');
	expect(calls.map(({ question }) => question)).toEqual(['all', 'all']);
});

it('removes results when the tab hides and reads again only on request', async () => {
	const calls = fixture();
	await screen.findByText('What is still missing');
	const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
	await fireEvent(document, new Event('visibilitychange'));
	hidden.mockRestore();
	expect(screen.queryByText('What is still missing')).toBeNull();
	expect(screen.getByText('Results are hidden')).toBeTruthy();
	expect(calls).toHaveLength(1);
	await fireEvent.click(button('Show results'));
	await screen.findByText('What is still missing');
	expect(calls).toHaveLength(2);
});

it('requires explicit selection and removes private output on withdrawal', async () => {
	const calls = fixture();
	await screen.findByText('What is still missing');
	await fireEvent.change(screen.getByLabelText('Question'), { target: { value: 'treatment' } });
	expect(calls).toHaveLength(1);
	expect((button('I agree to this one read') as HTMLButtonElement).disabled).toBe(true);
	await fireEvent.input(screen.getByLabelText('Date from your treatment history'), {
		target: { value: calls[0].from }
	});
	await fireEvent.click(button('I agree to this one read'));
	expect(await screen.findByText('Opis prywatny')).toBeTruthy();
	expect(calls[1]).toMatchObject({
		question: 'treatment',
		private: true,
		treatment_day: calls[0].from
	});
	await fireEvent.click(button('Withdraw and show all'));
	expect(screen.queryByText('Opis prywatny')).toBeNull();
	expect(calls[2].private).toBeUndefined();
	expect(calls[2].treatment_day).toBeUndefined();
});

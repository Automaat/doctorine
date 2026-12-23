import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import type { ComparisonRequest } from '$lib/comparisons';
import Report from './Report.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	sessionStorage.clear();
});

function fixture(failFirst = false) {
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
					coverage: { no_attempt: 1, no_opportunity: 2 },
					plan: ['energy'],
					offset_days: [],
					context_days: [],
					questions: request.private
						? [{ ...sensitive, readiness: 'insufficient', next: 'Opis prywatny' }]
						: [base, sensitive]
				})
			);
		})
	);
	render(Report, { props: { account: 11, initial: 'treatment' } });
	return calls;
}

it('preserves selected lag and pattern when retrying the first report', async () => {
	const calls = fixture(true);
	await screen.findByText(/Nie udało się odczytać danych/);
	await fireEvent.change(screen.getByLabelText('Okno wyniku'), { target: { value: '8-14' } });
	await fireEvent.change(screen.getByLabelText('Wzorzec pierwszej grupy'), {
		target: { value: 'run' }
	});
	await fireEvent.click(screen.getByText('Pokaż wyniki'));
	await screen.findByText('za mało danych');
	expect(calls[1]).toMatchObject({ question: 'all', lag: '8-14', pattern: 'run' });
	expect(calls[1].private).toBeUndefined();
});

it('opens all questions without private access, and pauses the plan independently', async () => {
	const calls = fixture();
	expect(await screen.findByText('za mało danych')).toBeTruthy();
	expect(screen.getByText('Wymaga zgody')).toBeTruthy();
	expect(screen.getByText(/Bez próby 1 · Bez okazji 2/)).toBeTruthy();
	expect(calls[0]).toMatchObject({ account_id: 11, question: 'all' });
	expect(calls[0].private).toBeUndefined();
	await fireEvent.click(screen.getByText('Wstrzymaj plan'));
	expect(screen.queryByText('Otwórz dziennik')).toBeNull();
	await fireEvent.click(screen.getByText('Wznów plan'));
	expect(screen.getByText('Otwórz dziennik')).toBeTruthy();
	expect(calls).toHaveLength(1);
});

it('requires explicit selection and removes private output on withdrawal', async () => {
	const calls = fixture();
	await screen.findByText('Wymaga zgody');
	await fireEvent.change(screen.getByLabelText('Pytanie'), { target: { value: 'treatment' } });
	expect(calls).toHaveLength(1);
	await fireEvent.input(screen.getByLabelText('Wybrana data z historii leczenia'), {
		target: { value: calls[0].from }
	});
	await fireEvent.click(screen.getByText('Zgadzam się na to porównanie'));
	expect(await screen.findByText('Opis prywatny')).toBeTruthy();
	expect(calls[1]).toMatchObject({
		question: 'treatment',
		private: true,
		treatment_day: calls[0].from
	});
	await fireEvent.click(screen.getByText('Wycofaj i wróć do wszystkich'));
	expect(screen.queryByText('Opis prywatny')).toBeNull();
	expect(calls[2].private).toBeUndefined();
	expect(calls[2].treatment_day).toBeUndefined();
});

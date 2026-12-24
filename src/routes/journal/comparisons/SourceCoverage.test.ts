import { cleanup, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import type { Comparison } from '$lib/comparisons';
import Result from './Result.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));
afterEach(cleanup);

const coverage = {
	source: 'work',
	complete: 8,
	zero: 2,
	partial: 3,
	missing: 4,
	excluded: 5,
	offset_changes: 1
};
const question: Comparison = {
	id: 'work_sleep',
	title: 'Praca i krótki sen',
	contrast: 'Dwie grupy',
	outcome: 'energy',
	unit: 'pkt',
	primary_lag: 'next',
	lag: '2-7',
	exploratory: true,
	private: false,
	readiness: 'insufficient',
	missing: [],
	next: 'Uzupełnij dane',
	eligible_days: 6,
	observed_days: 2,
	exposure_days: 1,
	reference_days: 1,
	independent_pairs: 0,
	pairs: []
};

it('separates input dates, observed zero, exclusions and matching windows', () => {
	render(Result, { props: { q: { ...question, source_coverage: coverage } } });
	expect(screen.getByText(/Pomiar aktywności na komputerze · pełne dni 8\/15/)).toBeTruthy();
	expect(screen.getByText(/z wartością zero 2 · Częściowe 3 · Brak danych 4/)).toBeTruthy();
	expect(
		screen.getByText(/Wykluczone z pełnych dni 5 · Zmiany przesunięcia UTC w źródle 1/)
	).toBeTruthy();
	expect(screen.getByText(/Pokrycie 2\/6/)).toBeTruthy();
	expect(screen.getByText(/Eksploracyjne · Dni 2–7/)).toBeTruthy();
	expect(screen.getByText(/trzy kolejne dni/)).toBeTruthy();
	expect(screen.getByText(/bez własnej średniej snu/)).toBeTruthy();
	expect(screen.queryByText(/^Różnica/)).toBeNull();
});

it('keeps partial movie durations out of complete dates and hides coverage on withdrawal', async () => {
	const q = {
		...question,
		id: 'movie_time',
		source_coverage: {
			...coverage,
			source: 'movies',
			complete: 0,
			zero: 0,
			excluded: 0,
			offset_changes: 0
		}
	};
	const view = render(Result, { props: { q } });
	expect(screen.getByText(/Czas oglądania · pełne dni 0\/7/)).toBeTruthy();
	expect(screen.getByText(/Liczba odtworzeń/)).toBeTruthy();
	await view.rerender({ q: { ...q, readiness: 'locked' } });
	expect(screen.queryByText(/pełne dni/)).toBeNull();
	await view.rerender({ q: { ...q, private: true } });
	expect(screen.queryByText(/pełne dni/)).toBeNull();
});

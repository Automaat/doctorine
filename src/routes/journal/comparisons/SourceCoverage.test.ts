import { cleanup, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import type { Comparison } from '$lib/comparisons';
import Result from './Result.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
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
	expect(screen.getByRole('heading', { name: 'Computer work' })).toBeTruthy();
	expect(fact('Full days')).toBe('8/15');
	expect(fact('of them zero')).toBe('2');
	expect(fact('Partial')).toBe('3');
	expect(fact('No data')).toBe('4');
	expect(fact('Full days left out')).toBe('5');
	expect(fact('Time zone changes')).toBe('1');
	expect(fact('Periods with an outcome')).toBe('2 of 6');
	expect(screen.getByText('exploratory')).toBeTruthy();
	expect(fact('When the outcome counts')).toBe('Days 2–7, usually next day');
	expect(screen.getByText(/three consecutive days/)).toBeTruthy();
	expect(screen.getByText(/without your own sleep average/)).toBeTruthy();
	expect(screen.queryByText(/on average/)).toBeNull();
	expect(screen.queryByText('Standard error')).toBeNull();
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
	expect(screen.getByRole('heading', { name: 'Viewing time' })).toBeTruthy();
	expect(fact('Full days')).toBe('0/7');
	expect(screen.getByText(/number of plays/)).toBeTruthy();
	await view.rerender({ q: { ...q, readiness: 'locked' } });
	expect(screen.queryByText('Full days')).toBeNull();
	await view.rerender({ q: { ...q, private: true } });
	expect(screen.queryByText('Full days')).toBeNull();
});

it('shows a measured zero difference with its error and the days that count', () => {
	render(Result, {
		props: {
			q: {
				...question,
				readiness: 'ready',
				exploratory: false,
				lag: 'next',
				difference: 0,
				uncertainty: 0.25,
				pairs: [
					{
						exposed: '2026-01-01',
						exposure_dates: ['2026-01-02'],
						reference: '2026-01-05',
						reference_dates: ['2026-01-05']
					}
				]
			}
		}
	});
	expect(screen.getByText('No difference on average')).toBeTruthy();
	expect(fact('Standard error')).toBe('0.25 pts');
	const [day] = screen.getAllByRole('listitem');
	expect(day.textContent?.replace(/\s+/g, ' ').trim()).toBe('1 Jan → 2 Jan and 5 Jan');
	expect(screen.queryByText('not enough data')).toBeNull();
});

it.each([
	['reading_regularity', 'reading', /Missing records do not mean/],
	['movie_playbacks', 'movies', /compare observed playback counts/],
	['nutrition_energy', 'nutrition', /compare logged meals/]
] as const)('explains partial records for %s', (id, source, caution) => {
	const q = { ...question, id, source_coverage: { ...coverage, source } };
	render(Result, { props: { q } });
	expect(screen.getByText(/Groups include partial records/)).toBeTruthy();
	expect(screen.getByText(caution)).toBeTruthy();
	expect(screen.queryByText(/Only full days|We compare viewing time/)).toBeNull();
});

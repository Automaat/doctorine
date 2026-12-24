import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { invalidate, onNavigate } from '$app/navigation';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import { load } from './+page';
import Page from './+page.svelte';
import { dayValue, history, measurements, monthRange, summary, type Sample } from './history';
import { groups } from './groups';
import { parseDate } from '@internationalized/date';

const place = vi.hoisted(() => ({ url: new URL('https://example.test/measurements'), data: {} }));
vi.mock('$app/state', () => ({ page: place }));
vi.mock('$app/navigation', () => ({
	goto: vi.fn(),
	invalidate: vi.fn(),
	onNavigate: vi.fn(),
	afterNavigate: vi.fn()
}));
vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));

beforeEach(() => {
	vi.useFakeTimers({ now: new Date('2026-03-29T12:00:00Z'), toFake: ['Date'] });
	stubDialogs();
});
afterEach(() => {
	cleanup();
	vi.useRealTimers();
	vi.clearAllMocks();
});

const sample = (metric: string, value: number, more: Partial<Sample> = {}): Sample => {
	const [, definition, unit] = measurements.find(([key]) => key === metric)!;
	return {
		day: '2026-03-28',
		source_id: 'garmin-personal',
		profile: '0123456789abcdef',
		priority: 10,
		sample_id: metric,
		revision: 1,
		quality: 'reported',
		observed_at: '2026-03-28T06:00:00Z',
		timezone: 'Europe/Warsaw',
		metric,
		definition,
		unit,
		value,
		...more
	};
};
const one = (metric: string, rows: Sample[] | null, month: string | null = null) => ({
	user: null,
	view: 'one' as const,
	today: '2026-03-29',
	range: monthRange(month, parseDate('2026-03-29')),
	selected: measurements.find(([key]) => key === metric)!,
	rows
});
const all = (rows: Sample[] | null) => ({
	user: null,
	view: 'all' as const,
	today: '2026-03-29',
	range: {
		days: ['2026-03-29', '2026-03-28', '2026-03-27'],
		from: '2026-03-27',
		to: '2026-03-29'
	},
	rows
});

async function request(address: string) {
	const fetch = vi.fn();
	vi.mocked(api.get).mockResolvedValue([]);
	const url = new URL(address, 'https://example.test');
	const result = await load({ fetch, url, depends: vi.fn() } as unknown as Parameters<
		typeof load
	>[0]);
	return { result, call: vi.mocked(api.get).mock.lastCall! };
}

it('groups every measurement exactly once', () => {
	const listed = groups().flatMap(({ items }) => items.map(([metric]) => metric));
	expect(listed.toSorted()).toEqual(measurements.map(([metric]) => metric).toSorted());
});

it.each(['/measurements', '/measurements?metric=nonsense&owner=5'])(
	'reads all measurements of 30 days at once from %s',
	async (address) => {
		const { result, call } = await request(address);
		expect(call[0]).toBe('/api/measurements/daily');
		expect(call[1]?.query).toEqual({
			from: '2026-02-28',
			to: '2026-03-29',
			metrics: measurements.map(([metric]) => metric).join(',')
		});
		expect(result).toMatchObject({ view: 'all' });
	}
);

it('reads one month of the chosen metric, with composition for weight', async () => {
	const weight = await request('/measurements?metric=weight&month=2024-02');
	expect(weight.call[0]).toBe('/api/measurements');
	expect(weight.call[1]?.query).toMatchObject({ from: '2024-02-01', to: '2024-02-29' });
	expect(weight.call[1]?.query?.metrics).toContain('fat_free_mass');
	const steps = await request('/measurements?metric=steps&month=2026-13');
	expect(steps.call[0]).toBe('/api/measurements/daily');
	expect(steps.call[1]?.query).toEqual({
		from: '2026-03-01',
		to: '2026-03-29',
		metrics: 'steps'
	});
});

it('takes one value per day the way Today does', () => {
	const value = (metric: string, ...rows: Sample[]) =>
		dayValue(
			history(
				['2026-03-28'],
				measurements.find(([key]) => key === metric)!,
				rows
			)[0]
		);
	expect(value('session', sample('session', 30), sample('session', 45))).toBe(75);
	expect(value('weight', sample('weight', 76), sample('weight', 77, { source_id: 'manual' }))).toBe(
		77
	);
	expect(
		value(
			'sleep',
			sample('sleep', 40, { ended_at: '2026-03-28T06:40:00Z' }),
			sample('sleep', 420, { ended_at: '2026-03-28T13:00:00Z' })
		)
	).toBe(420);
	expect(value('stress', sample('stress', 20), sample('stress', 30))).toBe(25);
	expect(value('stress')).toBeNull();
});

it('leaves an unfinished day out of the average of a daily sum only', () => {
	const days = ['2026-03-29', '2026-03-28', '2026-03-27', '2026-03-26'];
	const average = (metric: string) => {
		const selected = measurements.find(([key]) => key === metric)!;
		const rows = [
			sample(metric, 10, { day: days[0] }),
			sample(metric, 40, { day: days[1] }),
			sample(metric, 70, { day: days[2] })
		];
		return summary(history(days, selected, rows), selected, days[0]).average;
	};
	expect(average('steps')).toBe(55);
	expect(average('stress')).toBe(40);
});

it('shows measurements as tiles and names the ones without recent data', () => {
	render(Page, {
		props: { data: all([sample('sleep', 397), sample('steps', 3818)]) }
	});
	const tile = screen.getByRole('link', { name: /^Sleep yesterday 6 h 37 min/ });
	expect(tile.getAttribute('href')).toBe('/measurements?metric=sleep');
	expect(screen.getByRole('heading', { name: 'Movement' })).toBeTruthy();
	expect(screen.queryByRole('heading', { name: 'Heart' })).toBeNull();
	expect(screen.getByText('Overnight HRV').getAttribute('href')).toBe('/measurements?metric=hrv');
});

it('separates a failed read from an empty one', () => {
	const failed = render(Page, { props: { data: all(null) } });
	expect(screen.getByRole('alert').textContent).toContain('could not load');
	expect(screen.queryByText('Nothing in the last 30 days')).toBeNull();
	failed.unmount();
	render(Page, { props: { data: all([]) } });
	expect(screen.getByText('No measurements in the last 30 days')).toBeTruthy();
});

it('shows a month in words, with the source named and its identifiers left out', () => {
	const { container } = render(Page, {
		props: {
			data: one('sleep', [sample('sleep', 397), sample('sleep', 420, { day: '2026-03-27' })])
		}
	});
	expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Sleep');
	expect(screen.getByText(/Average this month 6 h 49 min/)).toBeTruthy();
	expect(screen.getAllByText(/2 of 29 days with readings/).length).toBeGreaterThan(0);
	expect(screen.getByText('A night belongs to the day you wake up.')).toBeTruthy();
	expect(container.textContent).toContain('Garmin');
	expect(container.textContent).not.toMatch(/0123456789abcdef|garmin-personal|2026-03/);
});

it('keeps a month being typed, and its error, while the page refreshes', async () => {
	place.url = new URL('https://example.test/measurements?metric=weight&month=2026-02');
	const february = (value: number) =>
		one('weight', [sample('weight', value, { day: '2026-02-10' })], '2026-02');
	const { rerender } = render(Page, { props: { data: february(72.5) } });
	const month = screen.getByLabelText<HTMLInputElement>('Month');
	month.type = 'text';
	await fireEvent.input(month, { target: { value: '2024-13' } });
	await fireEvent.submit(month.form!);
	expect(screen.getByRole('alert', { hidden: true }).textContent).toContain('YYYY-MM');
	await rerender({ data: february(71) });
	expect(screen.getAllByText('71 kg').length).toBeGreaterThan(0);
	expect(month.value).toBe('2024-13');
	expect(month.getAttribute('aria-invalid')).toBe('true');
	await rerender({ data: one('weight', [], '2026-01') });
	expect(month.value).toBe('2026-01');
	expect(screen.queryByRole('alert', { hidden: true })).toBeNull();
});

it('refreshes in place when the shown month is asked for again', async () => {
	place.url = new URL('https://example.test/measurements?metric=weight&month=2026-02');
	render(Page, { props: { data: one('weight', [], '2026-02') } });
	const { form } = screen.getByLabelText<HTMLInputElement>('Month');
	expect(await fireEvent.submit(form!)).toBe(false);
	expect(invalidate).toHaveBeenCalledWith('app:measurements');
});

it('names missing training details once and lists the ones a watch sent', () => {
	const workout = { ended_at: '2026-03-28T07:00:00Z', group_id: 'one', sample_id: 'one' };
	const later = {
		observed_at: '2026-03-28T16:00:00Z',
		ended_at: '2026-03-28T16:45:00Z',
		group_id: 'two',
		sample_id: 'two'
	};
	const effect: Sample = {
		...sample('session', 3.5, workout),
		metric: 'training_aerobic_effect',
		definition: 'garmin_training_effect',
		unit: 'score'
	};
	render(Page, {
		props: {
			data: one('session', [
				sample('session', 60, { ...workout, activity_category: 'running' }),
				sample('session', 45, later),
				effect
			])
		}
	});
	expect(screen.getAllByText('1 h 45 min').length).toBeGreaterThan(0);
	expect(screen.getByText('running')).toBeTruthy();
	expect(screen.getByText('Garmin, type unknown')).toBeTruthy();
	expect(screen.getByText('Aerobic effect').nextElementSibling?.textContent?.trim()).toBe('3.5');
	expect(screen.getAllByText('Moving time and training effects are missing')).toHaveLength(1);
});

const picker = () => screen.getByRole('button', { name: /^Choose a month, now/ });

it('returns focus to the month after a retry brings the readings back', async () => {
	const { rerender } = render(Page, { props: { data: one('weight', null, '2026-02') } });
	const retry = screen.getByRole('button', { name: 'Try again' });
	retry.focus();
	await fireEvent.click(retry);
	expect(invalidate).toHaveBeenCalledExactlyOnceWith('app:measurements');
	await rerender({
		data: one('weight', [sample('weight', 72.5, { day: '2026-02-10' })], '2026-02')
	});
	await vi.waitFor(() => expect(document.activeElement).toBe(picker()));
});

it.each(['Next month', 'This month'])(
	'returns focus to the month when following “%s” removes the link',
	async (name) => {
		const from = name === 'Next month' ? '2026-02' : '2026-01';
		const { rerender } = render(Page, { props: { data: one('weight', [], from) } });
		const link = screen.getByText(name).closest('a')!;
		link.closest('[popover]')?.removeAttribute('popover');
		link.focus();
		expect(document.activeElement).toBe(link);
		const leave = vi.mocked(onNavigate).mock.calls[0][0] as () => () => void;
		const arrive = leave();
		await rerender({ data: one('weight', [], '2026-03') });
		expect(document.activeElement).toBe(document.body);
		arrive();
		expect(document.activeElement).toBe(picker());
	}
);

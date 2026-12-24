import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { Supplement } from '$lib/types';
import { localDate, planText, quantity, servingsText } from '$lib/supplements';
import { stubDialogs } from '$lib/testDialogs';
import ScheduleForm from './ScheduleForm.svelte';
import DayPlan from './DayPlan.svelte';
import Preview from './Preview.svelte';
import Supplements from './+page.svelte';

const place = vi.hoisted(() => ({ url: new URL('https://example.test/supplements'), data: {} }));
vi.mock('$app/state', () => ({ page: place }));
vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn(), get: vi.fn() }, ApiError: Error }));
beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

const evidence = [
	{ id: 7, name: 'Marker', test_key: 'marker', exam_date: '2026-03-24', examination_id: 1 }
];
const item: Supplement = {
	id: 5,
	name: 'Synthetic',
	value: 'as written',
	notes: 'Original',
	frequency: 'weekly',
	created_at: '',
	updated_at: '',
	history: []
};
async function fill(label: string, value: string) {
	await fireEvent.input(screen.getByLabelText(label), { target: { value } });
}

const submit = () => fireEvent.click(screen.getByRole('button', { name: 'Save' }));

it('adds an alternating plan to a free-text product without changing its notes', async () => {
	const saved = vi.fn();
	render(ScheduleForm, { props: { item, action: 'start', evidence, saved } });
	await fill('Effective date', '2026-03-28');
	await fireEvent.click(screen.getByRole('radio', { name: 'Alternating A and B' }));
	await fill('Day A · servings', '1.5');
	await fill('Day A · times', '08:00, 18:00');
	await fill('Day B · servings', '0');
	await fill('Purpose', 'Synthetic purpose');
	await fill('Amount per serving', '1');
	await fireEvent.change(screen.getByLabelText('Unit'), { target: { value: 'g' } });
	await fireEvent.click(screen.getByText('Add ingredient'));
	await fill('Ingredient 1', 'EPA');
	await fireEvent.change(screen.getByLabelText('Ingredient unit 1'), { target: { value: 'mg' } });
	await fireEvent.click(screen.getByLabelText(/Marker/));
	await submit();
	expect(api.post).toHaveBeenCalledWith('/api/supplements/5/revisions', {
		revision: 0,
		action: 'start',
		effective_on: '2026-03-28',
		result_ids: [7],
		plan: {
			purpose: 'Synthetic purpose',
			anchor: '2026-03-28',
			a: { servings: '1.5', times: ['08:00', '18:00'] },
			b: { servings: '0', times: [] },
			product: { amount: '1', unit: 'g' },
			components: [{ name: 'EPA', amount: '', unit: 'mg', elemental: false }]
		}
	});
	await vi.waitFor(() => expect(saved).toHaveBeenCalledOnce());
});

it('resumes with original anchor and uses the paused revision for concurrency', async () => {
	const plan = {
		anchor: '2025-01-30',
		purpose: 'Test',
		a: { servings: '1', times: null },
		b: { servings: '2', times: null },
		components: null,
		product: { amount: '', unit: '' as const }
	};
	const paused: Supplement = {
		...item,
		history: [
			{
				revision: 1,
				recorded_at: '',
				action: 'start',
				effective_on: plan.anchor,
				plan,
				result_ids: [7]
			},
			{
				revision: 2,
				recorded_at: '',
				action: 'pause',
				effective_on: '2025-02-01',
				plan: null,
				result_ids: []
			}
		]
	};
	render(ScheduleForm, { props: { item: paused, action: 'resume', evidence, saved: vi.fn() } });
	await fill('Effective date', '2025-02-02');
	await submit();
	expect(api.post).toHaveBeenCalledWith(
		'/api/supplements/5/revisions',
		expect.objectContaining({
			action: 'resume',
			revision: 2,
			plan: expect.objectContaining({ anchor: plan.anchor }),
			result_ids: [7]
		})
	);
});

it('separates schedule phases, ingredients and purpose in the rendered history', () => {
	const product: Supplement = {
		...item,
		history: [
			{
				revision: 1,
				recorded_at: '2026-12-01T10:00:00Z',
				action: 'start',
				effective_on: '2026-12-01',
				result_ids: [],
				plan: {
					anchor: '2026-12-01',
					purpose: 'Cel',
					product: { amount: '1', unit: 'mg' },
					a: { servings: '1', times: ['21:00'] },
					b: { servings: '0', times: [] },
					components: [
						{ name: 'Ω'.repeat(120), elemental: false, amount: '1', unit: 'mg' },
						{ name: 'EPA', elemental: false, amount: '2', unit: 'mg' }
					]
				}
			}
		]
	};
	vi.mocked(api.get).mockResolvedValue([]);
	render(Supplements, {
		props: { data: { user: null, supplements: [product], evidence, reviews: [] } }
	});
	expect(screen.getByText('Alternating, day A: 1 serving at 21:00, day B: day off')).toBeTruthy();
	expect(screen.getByText(/1 mg, EPA 2 mg/)).toBeTruthy();
	expect(screen.getAllByText(/Purpose · Cel/).length).toBeGreaterThan(0);
});

it('corrects a future stop and displays its save timestamp in the local calendar', async () => {
	const recorded_at = new Date(2026, 2, 28, 0, 30).toISOString();
	const product: Supplement = {
		...item,
		history: [
			{
				revision: 1,
				recorded_at,
				action: 'start',
				effective_on: '2026-03-28',
				plan: {
					anchor: '2026-03-28',
					purpose: '',
					product: { amount: '', unit: '' },
					a: { servings: '1', times: [] },
					b: null,
					components: []
				},
				result_ids: []
			},
			{
				revision: 2,
				recorded_at,
				action: 'stop',
				effective_on: '2062-03-29',
				plan: null,
				result_ids: [7]
			}
		]
	};
	vi.mocked(api.get).mockResolvedValue([]);
	render(Supplements, {
		props: { data: { user: null, supplements: [product], evidence, reviews: [] } }
	});
	expect(screen.getAllByText('28 Mar 2026', { selector: 'time' })).toHaveLength(2);
	expect(screen.getByText('Stops on 29 Mar 2062')).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Options · Synthetic' }));
	await fireEvent.click(screen.getByText('Correct the latest entry'));
	const input = screen.getByLabelText('Effective date');
	expect(input.getAttribute('min')).toBe('2026-03-28');
	await fill('Effective date', '2026-03-29');
	await submit();
	expect(api.post).toHaveBeenCalledWith('/api/supplements/5/revisions', {
		revision: 2,
		action: 'stop',
		correction: true,
		effective_on: '2026-03-29',
		plan: null,
		result_ids: [7]
	});
});

it('previews local dates, showing cycle averages separately from days off', async () => {
	vi.mocked(api.get).mockResolvedValue([
		{
			date: '2026-03-28',
			products: [],
			totals: [{ name: 'DHA', amount: '20', unit: 'mg', cycle_average: '10' }]
		},
		{
			date: '2026-03-29',
			products: [
				{
					name: 'Synthetic',
					phase: 'B',
					dose: { servings: '0' },
					product: { amount: '0', unit: 'g' },
					product_cycle_average: '1',
					components: []
				}
			],
			totals: [{ name: 'DHA', amount: '0', unit: 'mg', cycle_average: '10' }]
		}
	]);
	render(Preview);
	expect(await screen.findByText('20 mg')).toBeTruthy();
	expect(api.get).toHaveBeenCalledWith(
		'/api/supplements/preview',
		expect.objectContaining({ query: { from: localDate() } })
	);
	await fireEvent.click(screen.getByText('Tomorrow'));
	expect(screen.getByText('Day off · Synthetic')).toBeTruthy();
	const product = screen.getByText('Synthetic, day off').closest('li')!;
	expect(product.textContent).toMatch(/this day 0 g\s+average a day\s+1 g/);
	expect(screen.getByText('0 mg')).toBeTruthy();
	expect(screen.getByText('average a day 10 mg')).toBeTruthy();
	expect(screen.queryByText('20 mg')).toBeNull();
});

it('lists a day by the hour, with doses without an hour last and days off apart', () => {
	const entry = (
		supplement_id: number,
		name: string,
		servings: string,
		times: string[] | null
	) => ({
		supplement_id,
		name,
		revision: 1,
		phase: 'Daily' as const,
		dose: { servings, times },
		product: { amount: '', unit: '' as const },
		product_cycle_average: '',
		components: [],
		minerals: []
	});
	render(DayPlan, {
		props: {
			day: {
				date: '2026-03-28',
				totals: [],
				elemental_mg: {},
				levothyroxine: [],
				products: [
					entry(1, 'Any hour', '1', null),
					entry(2, 'Evening', '1.5', ['21:00']),
					entry(3, 'Resting', '0', []),
					entry(4, 'Morning', '2', ['08:00', '18:00'])
				]
			}
		}
	});
	const names = ['Morning', 'Evening', 'Any hour'];
	const rows = screen
		.getAllByRole('listitem')
		.filter((row) => names.includes(row.querySelector('strong')?.textContent ?? ''));
	expect(rows.map((row) => row.querySelector('strong')?.textContent)).toEqual(names);
	expect(rows[1].textContent).toContain('1.5 servings');
	expect(rows[2].textContent).toContain('No time set');
	expect(screen.getByText('Day off · Resting')).toBeTruthy();
});

it('writes amounts and plans in Polish with the right noun forms', () => {
	document.documentElement.lang = 'pl';
	const dose = (servings: string, times: string[] | null = null) => ({ servings, times });
	expect(['1', '2', '5', '1.5', ''].map((servings) => servingsText(dose(servings)))).toEqual([
		'1 porcja',
		'2 porcje',
		'5 porcji',
		'1,5 porcji',
		'liczba porcji nieznana'
	]);
	expect(quantity({ amount: '0.25', unit: 'IU' })).toBe('0,25 j.m.');
	const plan = {
		anchor: '2026-12-01',
		purpose: '',
		product: { amount: '', unit: '' as const },
		components: null,
		a: dose('2', ['08:00', '18:00']),
		b: null
	};
	expect(planText(plan)).toBe('2 porcje dziennie o 08:00 i 18:00');
	expect(planText({ ...plan, b: dose('0') })).toBe(
		'Na zmianę, dzień A: 2 porcje o 08:00 i 18:00, dzień B: przerwa'
	);
});

it('accepts a decimal comma and sends a point', async () => {
	vi.mocked(api.post).mockResolvedValue({});
	render(ScheduleForm, { props: { action: 'start', evidence: [], saved: vi.fn() } });
	await fireEvent.input(screen.getByLabelText(/^Name/), { target: { value: 'New' } });
	await fill('Servings a day', '0,5');
	await fill('Amount per serving', '1,25');
	await fireEvent.click(screen.getByRole('button', { name: 'Add supplement' }));
	expect(api.post).toHaveBeenCalledWith('/api/supplements', {
		name: 'New',
		notes: '',
		start: expect.objectContaining({
			action: 'start',
			effective_on: localDate(),
			plan: expect.objectContaining({
				a: { servings: '0.5', times: [] },
				product: { amount: '1.25', unit: '' }
			})
		})
	});
});

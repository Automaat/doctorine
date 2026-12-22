import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { Supplement } from '$lib/types';
import { localDate } from '$lib/supplements';
import ScheduleForm from './ScheduleForm.svelte';
import Preview from './Preview.svelte';
import Supplements from './+page.svelte';

vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn(), get: vi.fn() }, ApiError: Error }));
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

it('adds an alternating plan to a free-text product without changing its notes', async () => {
	const close = vi.fn();
	render(ScheduleForm, { props: { item, action: 'start', evidence, close } });
	await fill('Effective date', '2026-03-28');
	await fireEvent.change(screen.getByLabelText('Repeat'), { target: { selectedIndex: 1 } });
	await fill('Day A servings', '1.5');
	await fill('Day A times (optional)', '08:00, 18:00');
	await fill('Day B servings', '0');
	await fill('Purpose', 'Synthetic purpose');
	await fill('Product per serving', '1');
	await fireEvent.change(screen.getByLabelText('Product unit'), { target: { value: 'g' } });
	await fireEvent.click(screen.getByText('Add ingredient'));
	await fill('Ingredient 1', 'EPA');
	await fireEvent.change(screen.getByLabelText('Ingredient 1 unit'), { target: { value: 'mg' } });
	await fireEvent.click(screen.getByLabelText(/Marker/));
	await fireEvent.click(screen.getByText('Save revision'));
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
	expect(close).toHaveBeenCalledWith(true);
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
	render(ScheduleForm, { props: { item: paused, action: 'resume', evidence, close: vi.fn() } });
	await fill('Effective date', '2025-02-02');
	await fireEvent.click(screen.getByText('Save revision'));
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
	expect(screen.getByText(/21:00 \/ B · Day off/)).toBeTruthy();
	expect(screen.getByText(/1 mg · EPA 2 mg/)).toBeTruthy();
	expect(screen.getByText(/Alternating A\/B · Cel/)).toBeTruthy();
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
	expect(screen.getAllByText('2026-03-28', { selector: 'time' })).toHaveLength(2);
	await fireEvent.click(screen.getByText('Correct latest'));
	const input = screen.getByLabelText('Effective date');
	expect(input.getAttribute('min')).toBe('2026-03-28');
	await fill('Effective date', '2026-03-29');
	await fireEvent.click(screen.getByText('Save revision'));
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
	expect(screen.getByText('Day off')).toBeTruthy();
	expect(screen.getByText(/Product day total · 0 g · Cycle average \/ day · 1 g/)).toBeTruthy();
	expect(screen.getByText('0 mg')).toBeTruthy();
	expect(screen.getByText('10 mg')).toBeTruthy();
	expect(screen.queryByText('20 mg')).toBeNull();
});

import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { TestOrder } from '$lib/types';
import type { Revision } from '$lib/supplements';
import { localDate } from '$lib/supplements';
import { nowQueue } from '$lib/testOrders';
import Review from './Review.svelte';

vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn(), patch: vi.fn() } }));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

const current: Revision = {
	revision: 2,
	recorded_at: '',
	action: 'change',
	effective_on: '2026-03-28',
	plan: {
		purpose: 'Synthetic purpose',
		anchor: '2026-03-01',
		a: { servings: '2', times: [] },
		b: null,
		components: [],
		product: { amount: '', unit: '' }
	},
	result_ids: [8, 99]
};
const props = {
	id: 5,
	current,
	today: '2026-03-30',
	evidence: [
		{ id: 9, exam_date: '2026-03-29', examination_id: 10, test_key: 'other', name: 'Unrelated' },
		{ id: 8, exam_date: '2026-02-20', examination_id: 7, test_key: 'marker', name: 'Historical' }
	]
};
const review: TestOrder = {
	id: 42,
	supplement_id: 5,
	supplement_revision: 2,
	revision: 3,
	status: 'requested',
	requirements: [['marker'], ['second', 'alternative']],
	test_keys: ['marker', 'second', 'alternative'],
	requested_on: '2026-03-28',
	due_on: '2026-05-01',
	today: '2026-03-30',
	reason: 'Synthetic',
	source: 'Supplement review',
	candidates: [{ id: 22, date: '2026-03-30', keys: ['marker'] }],
	date_source: 'Order',
	manual_only: false,
	preparation: '',
	cadence_months: 0,
	previous_id: null,
	completed_on: null,
	examination_id: null,
	evidence_ids: [],
	notes: null,
	created_at: '',
	updated_at: ''
};

it('shows elapsed calendar days and only relevant confirmed context, with digest off by default', async () => {
	render(Review, { props });
	expect(screen.getByText(/29 days since 2026-03-01/)).toBeTruthy();
	expect(screen.getByText(/Purpose · Synthetic purpose/)).toBeTruthy();
	expect(screen.getByText(/Historical/).getAttribute('href')).toBe('/examinations/7');
	expect(screen.queryByText(/Unrelated/)).toBeNull();
	await fireEvent.click(screen.getByText('Plan a review'));
	await fireEvent.change(screen.getByLabelText('Review timing'), { target: { selectedIndex: 1 } });
	await fireEvent.input(screen.getByLabelText('Days from today'), { target: { value: '14' } });
	const due = new Date(localDate() + 'T00:00:00Z');
	due.setUTCDate(due.getUTCDate() + 14);
	await fireEvent.click(screen.getByText('Schedule review'));
	expect(api.post).toHaveBeenCalledWith(
		'/api/supplements/5/reviews',
		expect.objectContaining({
			revision: 2,
			requirements: [['marker']],
			due_on: due.toISOString().slice(0, 10),
			digest: false,
			request_key: expect.any(String)
		})
	);
});

it('separates missing evidence from prior context and keeps snoozed results out of Now', async () => {
	render(Review, { props: { ...props, review } });
	expect(screen.getByText('Missing results').parentElement?.textContent).toContain(
		'second or alternative'
	);
	expect(screen.queryByText('Confirm completion')).toBeNull();
	expect(screen.queryByText('Confirm match')).toBeNull();
	expect(nowQueue(review)).toBe(true);
	expect(nowQueue({ ...review, date_source: 'Deferred' })).toBe(false);
	await fireEvent.click(screen.getByText('Reschedule or edit review'));
	await fireEvent.click(screen.getByLabelText(/Include this review/));
	await fireEvent.click(screen.getByText('Save review'));
	expect(api.patch).toHaveBeenCalledWith('/api/supplements/reviews/42', {
		revision: 3,
		plan: { requirements: review.requirements, due_on: review.due_on },
		digest: true
	});
});

it('requires explicit selection before combining candidates and never changes the dose', async () => {
	const candidates = [...review.candidates, { id: 23, date: '2026-03-30', keys: ['second'] }];
	render(Review, { props: { ...props, review: { ...review, candidates } } });
	await fireEvent.click(screen.getByLabelText(/2026-03-30 · marker/));
	expect(screen.queryByText('Combine and complete')).toBeNull();
	await fireEvent.click(screen.getByLabelText(/2026-03-30 · second/));
	await fireEvent.click(screen.getByText('Combine and complete'));
	expect(api.patch).toHaveBeenCalledWith('/api/supplements/reviews/42', {
		revision: 3,
		status: 'completed',
		evidence_ids: [22, 23]
	});
	expect(api.post).not.toHaveBeenCalled();
});

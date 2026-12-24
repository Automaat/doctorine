import { parseDate } from '@internationalized/date';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { ComparisonRequest } from '$lib/comparisons';
import Page from './+page.svelte';
import type { PageData } from './$types';
import { reviewDays } from './review';

vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn() } }));
vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/weekly') } }));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

function weekly(id: number | null, end = '2026-03-30'): PageData {
	const today = '2026-03-30';
	return {
		user: id === null ? null : { id, username: 'test', name: 'Test', isAdmin: false },
		days: reviewDays(end, parseDate(today)),
		clock: { today, instant: Date.parse(today + 'T12:00:00Z') },
		daily: [],
		samples: [],
		nights: [],
		health: [],
		events: [],
		experiments: [],
		plan: { orders: [], unverified: false }
	};
}

function report(body: unknown) {
	const { from, to, account_id } = body as ComparisonRequest;
	const previous =
		to === '2026-03-29'
			? { from: '2025-09-29', to: '2025-12-28' }
			: { from: '2025-09-22', to: '2025-12-21' };
	return {
		previous: { ...previous, questions: [], coverage: {}, offset_days: [], context_days: [] },
		from,
		to,
		coverage: { routine: account_id },
		offset_days: [],
		context_days: [],
		questions: [
			{
				id: 'test',
				title: 'Test',
				private: false,
				readiness: 'insufficient',
				missing: [],
				next: 'Test'
			}
		]
	};
}

const open = () => fireEvent.click(screen.getByText('Show summary'));

it('preserves weekly sections and requires a fresh opt-in after account changes', async () => {
	vi.mocked(api.post).mockImplementation(async (_, body) => report(body));
	const { rerender } = render(Page, { data: weekly(null) });
	expect(screen.getByRole('heading', { name: 'The week in numbers' })).toBeTruthy();
	expect(screen.getByRole('heading', { name: 'What is next' })).toBeTruthy();
	expect(screen.queryByText('Show summary')).toBeNull();
	await rerender({ data: weekly(7) });
	expect(api.post).not.toHaveBeenCalled();
	await open();
	await screen.findByText(/^days with a routine rating 7/);
	expect(api.post).toHaveBeenLastCalledWith(
		'/api/journal/comparisons',
		{
			account_id: 7,
			from: '2025-12-29',
			to: '2026-03-29',
			question: 'all',
			include_previous: true
		},
		expect.anything()
	);
	await rerender({ data: weekly(9) });
	expect(screen.queryByText(/routine rating 7/)).toBeNull();
	expect(api.post).toHaveBeenCalledTimes(1);
	await open();
	await screen.findByText(/^days with a routine rating 9/);
	await fireEvent.click(screen.getByText('Hide summary'));
	expect(screen.queryByText(/routine rating 9/)).toBeNull();
	expect(screen.getByRole('heading', { name: 'How this works' })).toBeTruthy();
	expect(api.post).toHaveBeenCalledTimes(2);
});

it('cancels the old week on navigation and never reopens it after logout', async () => {
	const pending = Promise.withResolvers<ReturnType<typeof report>>();
	const post = vi.mocked(api.post);
	post.mockReturnValueOnce(pending.promise).mockImplementation(async (_, body) => report(body));
	const { rerender } = render(Page, { data: weekly(7) });
	expect(post).not.toHaveBeenCalled();
	await open();
	expect(post).toHaveBeenCalledTimes(1);
	const signal = post.mock.calls[0][2]?.signal;
	await rerender({ data: weekly(7, '2026-03-22') });
	expect(signal?.aborted).toBe(true);
	expect(post).toHaveBeenCalledTimes(1);
	await open();
	await screen.findByText(/^days with a routine rating 7/);
	expect(post.mock.calls[1][1]).toEqual({
		account_id: 7,
		from: '2025-12-22',
		to: '2026-03-22',
		question: 'all',
		include_previous: true
	});
	pending.resolve(report(post.mock.calls[0][1]));
	await rerender({ data: weekly(null, '2026-03-22') });
	expect(screen.queryByText(/routine rating/)).toBeNull();
	expect(screen.queryByText('Show summary')).toBeNull();
	expect(post).toHaveBeenCalledTimes(2);
});

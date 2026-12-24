import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import total from '../../../lightroom/aggregate.json';
import Page from './+page.svelte';
import { stubDialogs } from '$lib/testDialogs';
import { choose } from './testing';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.useRealTimers();
	vi.resetAllMocks();
});

const user = { id: 7, username: 'test', name: 'Test', isAdmin: false };
const photography = { source: 'device', purpose: 'photography', revision: 1, granted: true };
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
const totals = () =>
	vi.mocked(api.get).mock.calls.filter(([path]) => path === '/api/sync/aggregates');

it('waits for check-in and loading, coexists with Work and hides while editing', async () => {
	const entries = Promise.withResolvers<never[]>();
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true },
			{ ...photography, purpose: 'work' },
			{ ...photography, purpose: 'calendar' },
			photography
		])
		.mockReturnValueOnce(entries.promise)
		.mockResolvedValue([]);
	render(Page, { data: { user } });
	const skip = await screen.findByRole('button', { name: 'Skip' });
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
	await fireEvent.click(skip);
	await screen.findByText('Loading the journal…');
	expect(api.get).toHaveBeenCalledTimes(2);
	entries.resolve([]);
	await screen.findByText('No Lightroom totals for this day');
	await screen.findByText('No totals for this day');
	const families = totals().map(([, options]) => options?.query?.family);
	expect(families.sort()).toEqual(['photography', 'work']);
	await choose('Add entry', 'How I feel');
	expect(screen.queryByText('Photography')).toBeNull();
	expect(api.post).not.toHaveBeenCalled();
});

it('keeps revoked history scoped to the selected day and the signed-in owner', async () => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-01-04T12:00:00'));
	let consents = [{ ...photography, granted: false, revision: 2 }];
	vi.mocked(api.get).mockImplementation(async (path, options) => {
		if (path === '/api/consents') return consents;
		if (path === '/api/sync/aggregates' && options?.query?.to === total.day) return [total];
		return [];
	});
	const { rerender } = render(Page, { data: { user } });
	await screen.findByText('No Lightroom totals for this day');
	screen.getByText(/Lightroom is off/);
	const input = screen.getByLabelText('Journal day');
	await fireEvent.change(input, { target: { value: total.day } });
	await fireEvent.blur(input);
	await screen.findByText('Only part of the day was recorded');
	expect(fact('Time estimated from photos')).toBe('1 min');
	expect(fact('Measured time')).toBe('no data');
	const requests = totals();
	expect(requests).toHaveLength(2);
	expect(requests[0][1]?.signal?.aborted).toBe(true);
	expect(requests[1][1]?.query).toEqual({ family: 'photography', from: total.day, to: total.day });

	consents = [
		{ ...photography, source: 'other' },
		{ ...photography, purpose: 'calendar' },
		{ ...photography, granted: false, revision: 0 }
	];
	await rerender({ data: { user: { ...user, id: 8 } } });
	await screen.findByText('The journal is off');
	expect(requests[1][1]?.signal?.aborted).toBe(true);
	expect(screen.queryByText('Photography')).toBeNull();
	expect(totals()).toHaveLength(2);
	expect(api.post).not.toHaveBeenCalled();
});

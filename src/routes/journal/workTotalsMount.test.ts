import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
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
const work = { source: 'device', purpose: 'work', revision: 1, granted: true };
const aggregates = '/api/sync/aggregates';

it('waits for the check-in and journal load, then unmounts while editing', async () => {
	const journal = { source: 'doctorine', purpose: 'journal', revision: 1, granted: true };
	let finish!: () => void;
	const loading = new Promise<void>((resolve) => {
		finish = resolve;
	});
	vi.mocked(api.get).mockImplementation(async (path) => {
		if (path === '/api/consents') return [journal, work];
		if (path === '/api/journal') await loading;
		return [];
	});
	render(Page, { data: { user } });
	const skip = await screen.findByRole('button', { name: 'Skip' });
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
	await fireEvent.click(skip);
	await screen.findByText('Loading the journal…');
	expect(screen.queryByText('Work and hobbies')).toBeNull();
	expect(api.get).toHaveBeenCalledTimes(2);
	finish();
	await screen.findByText('No totals for this day');
	const request = vi.mocked(api.get).mock.calls.find(([path]) => path === aggregates);
	expect(request?.[1]?.signal?.aborted).toBe(false);
	await choose('Add entry', 'How I feel');
	expect(request?.[1]?.signal?.aborted).toBe(true);
	expect(screen.queryByText('Work and hobbies')).toBeNull();
	expect(api.post).not.toHaveBeenCalled();
});

it('reads retained work by source day and drops the panel on account change', async () => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-10-26T12:00:00'));
	const day = '2026-10-25';
	let owner = true;
	vi.mocked(api.get).mockImplementation(async (path, options) => {
		if (path === '/api/consents') return owner ? [{ ...work, granted: false, revision: 2 }] : [];
		if (path === aggregates && options?.query?.to === day)
			return [{ day, coverage: 'partial', offset_minutes: 120, values: { active_seconds: 90000 } }];
		return [];
	});
	const { rerender } = render(Page, { data: { user } });
	await screen.findByText('No totals for this day');
	const input = screen.getByLabelText('Journal day');
	await fireEvent.change(input, { target: { value: day } });
	await fireEvent.blur(input);
	await screen.findByText('25 h');
	const requests = vi.mocked(api.get).mock.calls.filter(([path]) => path === aggregates);
	expect(requests).toHaveLength(2);
	expect(requests[0][1]?.signal?.aborted).toBe(true);
	expect(requests[1][1]?.query).toEqual({ family: 'work', from: '2026-09-25', to: day });
	owner = false;
	await rerender({ data: { user: { ...user, id: 8 } } });
	await screen.findByText('The journal is off');
	expect(requests[1][1]?.signal?.aborted).toBe(true);
	expect(screen.queryByText('25 h')).toBeNull();
	expect(screen.queryByText('Work and hobbies')).toBeNull();
	expect(api.post).not.toHaveBeenCalled();
});

it('ignores other purposes, unrelated sources and an untouched work consent', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ ...work, purpose: 'calendar' },
			{ ...work, source: 'other' },
			{ ...work, granted: false, revision: 0 }
		])
		.mockResolvedValue([]);
	render(Page, { data: { user } });
	await screen.findByText('The journal is off');
	expect(screen.queryByText('Work and hobbies')).toBeNull();
	expect(api.get).toHaveBeenCalledTimes(2);
});

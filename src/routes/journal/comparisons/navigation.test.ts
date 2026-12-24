import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Page from '../+page.svelte';
import { stubDialogs } from '$lib/testDialogs';
import { choose } from '../testing';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
vi.mock('$app/state', () => ({
	page: { url: new URL('http://localhost/journal'), data: {} }
}));

beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

it('keeps comparisons one plain link away from the signed-in journal without loading a report', async () => {
	const user = { id: 7, username: 'test', name: 'Test', isAdmin: false };
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents'
			? [
					{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true },
					{ source: 'device', purpose: 'work', revision: 1, granted: true }
				]
			: []
	);
	const link = (name: string) => screen.queryByRole('link', { name })?.getAttribute('href');
	const { rerender } = render(Page, { data: { user: null } });
	expect(link('Comparisons')).toBeUndefined();
	expect(api.get).not.toHaveBeenCalled();
	await rerender({ data: { user } });
	const skip = await screen.findByRole('button', { name: 'Skip' });
	expect(link('Comparisons')).toBe('/journal/comparisons');
	expect(link('Travel and days')).toBe('/journal/timeline');
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual(['/api/consents']);
	await fireEvent.click(skip);
	await screen.findByText('No totals for this day');
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal',
		'/api/sync/aggregates'
	]);
	await choose('Add entry', 'How I feel');
	expect(api.post).not.toHaveBeenCalled();
});

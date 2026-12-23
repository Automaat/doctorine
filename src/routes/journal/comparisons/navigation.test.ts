import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Page from '../+page.svelte';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

it('offers a plain comparison link after the signed-in check-in without loading a report', async () => {
	const user = { id: 7, username: 'test', name: 'Test', isAdmin: false };
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents'
			? [
					{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true },
					{ source: 'device', purpose: 'work', revision: 1, granted: true }
				]
			: []
	);
	const link = () => screen.queryByRole('link', { name: 'Porównania' });
	const { rerender } = render(Page, { data: { user: null } });
	expect(link()).toBeNull();
	expect(api.get).not.toHaveBeenCalled();
	await rerender({ data: { user } });
	const skip = await screen.findByText('Pomiń wpis');
	expect(link()).toBeNull();
	await fireEvent.click(skip);
	await screen.findByText('No device totals for this day.');
	expect(link()?.getAttribute('href')).toBe('/journal/comparisons');
	expect(screen.getByText('Travel and daily context')).toBeTruthy();
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal',
		'/api/sync/aggregates'
	]);
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Add entry'));
	expect(link()).toBeNull();
});

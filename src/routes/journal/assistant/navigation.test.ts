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

const user = { id: 8, username: 'test', name: 'Test', isAdmin: false };
const assistant = () => screen.queryByRole('link', { name: 'Assistant' })?.getAttribute('href');

it('starts nothing for the assistant through check-in, loading and editing', async () => {
	const entries = Promise.withResolvers<never[]>();
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true }
		])
		.mockReturnValueOnce(entries.promise);
	const { rerender } = render(Page, { data: { user: null } });
	expect(assistant()).toBeUndefined();
	expect(api.get).not.toHaveBeenCalled();
	await rerender({ data: { user } });
	await fireEvent.click(await screen.findByRole('button', { name: 'Skip' }));
	await screen.findByText('Loading the journal…');
	entries.resolve([]);
	await screen.findByText('No entries for this day');
	expect(assistant()).toBe('/journal/assistant');
	expect(screen.queryByText('Turn on the assistant')).toBeNull();
	await choose('Add entry', 'How I feel');
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal'
	]);
	expect(api.post).not.toHaveBeenCalled();
});

it('leaves journal access off and mounts only the link', async () => {
	vi.mocked(api.get).mockResolvedValue([]);
	render(Page, { data: { user } });
	await screen.findByText('The journal is off');
	expect(assistant()).toBe('/journal/assistant');
	expect(screen.queryByText('Turn on the assistant')).toBeNull();
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal'
	]);
	expect(api.post).not.toHaveBeenCalled();
});

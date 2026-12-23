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

const user = { id: 8, username: 'test', name: 'Test', isAdmin: false };
const assistant = () => screen.queryByRole('link', { name: 'Asystent dziennika' });

it('keeps the assistant behind the signed-in check-in, loading and editor states', async () => {
	const entries = Promise.withResolvers<never[]>();
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true }
		])
		.mockReturnValueOnce(entries.promise);
	const { rerender } = render(Page, { data: { user: null } });
	expect(assistant()).toBeNull();
	expect(api.get).not.toHaveBeenCalled();
	await rerender({ data: { user } });
	const skip = await screen.findByText('Pomiń wpis');
	expect(assistant()).toBeNull();
	await fireEvent.click(skip);
	await screen.findByText('Loading journal…');
	expect(assistant()).toBeNull();
	entries.resolve([]);
	await screen.findByText('No entries for this day.');
	expect(assistant()?.getAttribute('href')).toBe('/journal/assistant');
	expect(screen.getByRole('link', { name: 'Porównania' }).getAttribute('href')).toBe(
		'/journal/comparisons'
	);
	await fireEvent.click(screen.getByText('Add entry'));
	expect(assistant()).toBeNull();
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal'
	]);
	expect(api.post).not.toHaveBeenCalled();
});

it('leaves journal access off and mounts only the link alongside the existing panels', async () => {
	vi.mocked(api.get).mockResolvedValue([]);
	render(Page, { data: { user } });
	await screen.findByText('Grant Doctorine journal access to add entries.');
	expect(assistant()?.getAttribute('href')).toBe('/journal/assistant');
	expect(screen.getByText('Consent settings')).toBeTruthy();
	expect(screen.getByText('Travel and daily context')).toBeTruthy();
	expect(screen.queryByText('Włącz asystenta na ten widok')).toBeNull();
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal'
	]);
	expect(api.post).not.toHaveBeenCalled();
});

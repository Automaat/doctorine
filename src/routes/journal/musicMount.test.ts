import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Page from './+page.svelte';
import fixture from './music.fixture.json';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.useRealTimers();
});

const user = { id: fixture.account_id, username: 'test', name: 'Test', isAdmin: false };
const music = { source: 'device', purpose: 'music', revision: 1, granted: true };
const show = 'Show listening totals';
const reads = () =>
	vi.mocked(api.get).mock.calls.filter(([, options]) => options?.query?.family === 'music');

it('keeps check-in first and waits for a deliberate music read alongside other panels', async () => {
	const entries = Promise.withResolvers<never[]>();
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true },
			...['work', 'calendar', 'photography'].map((purpose) => ({ ...music, purpose })),
			music
		])
		.mockReturnValueOnce(entries.promise)
		.mockResolvedValue([]);
	render(Page, { data: { user } });
	const skip = await screen.findByText('Pomiń wpis');
	expect(screen.queryByText(show)).toBeNull();
	await fireEvent.click(skip);
	await screen.findByText('Loading journal…');
	expect(screen.queryByText(show)).toBeNull();
	entries.resolve([]);
	await screen.findByText(/No totals saved/);
	await screen.findByText('No device totals for this day.');
	screen.getByRole('link', { name: 'Asystent dziennika' });
	expect(reads()).toHaveLength(0);
	await fireEvent.click(screen.getByText(show));
	await screen.findByText('No listening totals for this day.');
	expect(reads()).toHaveLength(1);
	await fireEvent.click(screen.getByText('Add entry'));
	expect(screen.queryByText('Apple Music')).toBeNull();
	expect(reads()[0][1]?.signal?.aborted).toBe(true);
	expect(api.post).not.toHaveBeenCalled();
});

it('limits revoked access to history and withdrawal and resets on day and owner changes', async () => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-03-16T12:00:00'));
	let consents = [{ ...music, granted: false, revision: 2 }];
	vi.mocked(api.get).mockImplementation(async (path, options) => {
		if (path === '/api/consents') return consents;
		if (options?.query?.family === 'music' && options.query.to === fixture.aggregates[0].day)
			return fixture.aggregates;
		return [];
	});
	const view = render(Page, { data: { user } });
	await fireEvent.click(await screen.findByText(show));
	await screen.findByText('No listening totals for this day.');
	const date = screen.getByLabelText('Journal day');
	await fireEvent.change(date, { target: { value: fixture.aggregates[0].day } });
	await fireEvent.blur(date);
	await fireEvent.click(await screen.findByText(show));
	await screen.findByText('2 min 5 s · partial · Plays: 2 · Skips: 1');
	expect(reads()[0][1]?.signal?.aborted).toBe(true);
	expect(screen.queryByText('Correct listening totals')).toBeNull();
	screen.getByText('Withdraw listening totals');
	consents = [
		{ ...music, revision: 0, granted: false },
		{ ...music, source: 'other' },
		{ ...music, purpose: 'healthkit_steps' }
	];
	await view.rerender({ data: { user: { ...user, id: 8 } } });
	await screen.findByText('No entries for this day.');
	expect(reads()[1][1]?.signal?.aborted).toBe(true);
	expect(screen.queryByText('Apple Music')).toBeNull();
	expect(reads()).toHaveLength(2);
	expect(api.post).not.toHaveBeenCalled();
});

import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import MovieTotals from './MovieTotals.svelte';
import Journal from './Journal.svelte';
import fixture from './movies.fixture.json';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const day = '2026-02-01';
const account = 7;
const row = {
	family: 'movies',
	day,
	revision: 3,
	coverage: 'partial',
	values: { movies: 1, watching_seconds: 123 }
};
const refresh = () => fireEvent.click(screen.getByRole('button', { name: 'Refresh movie totals' }));
const path = '/api/sync/aggregates';

it('reloads the observed playback handoff without inferring unique movies or complete time', async () => {
	const selected = fixture.aggregates[0];
	vi.mocked(api.get).mockResolvedValue(fixture.aggregates);
	const props = { account: fixture.account_id, day: selected.day };
	const first = render(MovieTotals, props);
	await refresh();
	await screen.findByText('0 min 45 s');
	first.unmount();
	render(MovieTotals, props);
	await refresh();
	await screen.findByText('Observed playbacks');
	screen.getByText('2');
	screen.getByText('0 min 45 s');
	screen.getByText('Partial');
	expect(api.get).toHaveBeenLastCalledWith(path, {
		query: {
			family: 'movies',
			from: selected.day,
			to: selected.day,
			account_id: fixture.account_id
		}
	});
});

it('keeps owner review after revocation and leaves unconfigured movie collection idle', async () => {
	const revoked = { source: 'device', purpose: 'movies', revision: 2, granted: false };
	vi.mocked(api.get)
		.mockResolvedValueOnce([{ ...revoked, revision: 0 }])
		.mockResolvedValueOnce([]);
	const first = render(Journal, { account });
	await screen.findByText('The journal is off');
	expect(screen.queryByLabelText('Journal day')).toBeNull();
	expect(screen.queryByText('Refresh movie totals')).toBeNull();
	first.unmount();
	vi.mocked(api.get).mockResolvedValueOnce([revoked]).mockResolvedValueOnce([]);
	render(Journal, { account });
	await screen.findByText('Refresh movie totals');
	screen.getByLabelText('Journal day');
	expect(api.get).not.toHaveBeenCalledWith(path, expect.anything());
	expect(api.post).not.toHaveBeenCalled();
});

it('provides the consent revision for this account’s movies-only client without exposing a key', async () => {
	const grant = {
		account_id: account,
		id: 8,
		cursor: 0,
		scopes: { movies: 3 },
		token: 'hidden',
		expires_at: '2099-01-01'
	};
	vi.mocked(api.get).mockResolvedValueOnce([
		grant,
		{ ...grant, id: 9, account_id: 8 },
		{ ...grant, id: 10, scopes: { movies: 3, calendar: 1 } }
	]);
	render(MovieTotals, { day, account });
	await fireEvent.click(screen.getByText('Jellyfin connection'));
	await fireEvent.click(screen.getByRole('button', { name: 'Check movie pairing' }));
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/sync/clients');
	await screen.findByText(/Account 7 · Device no. 8 · Connected · Consent version 3 · Position 0/);
	expect(screen.queryByText(/Device no. 9|Device no. 10|hidden/)).toBeNull();
});

it('reads on demand and withdraws with session ownership even without active consent', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([row])
		.mockResolvedValueOnce([{ ...row, withdrawn: true }]);
	render(MovieTotals, { day, account });
	expect(api.get).not.toHaveBeenCalled();
	await refresh();
	expect(api.get).toHaveBeenCalledExactlyOnceWith(path, {
		query: { family: 'movies', from: day, to: day, account_id: account }
	});
	await screen.findByText('2 min 3 s');
	screen.getByText('Observed playbacks');
	screen.getByText('Partial');
	await fireEvent.click(screen.getByText('Withdraw movie totals'));
	expect(api.post).not.toHaveBeenCalled();
	await screen.findByText(/1 Feb 2026/);
	await fireEvent.click(await screen.findByRole('button', { name: 'Confirm withdrawal' }));
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, {
		account_id: account,
		aggregate: { family: 'movies', day, revision: 4, withdrawn: true }
	});
	await screen.findByText(/Movie totals withdrawn/);
	expect(screen.queryByText('2 min 3 s')).toBeNull();
});

it('distinguishes empty days, unavailable values, observed zero and unavailable service', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([{ ...row, values: { movies: 0 } }])
		.mockRejectedValueOnce(new Error('private data'));
	render(MovieTotals, { day, account });
	await refresh();
	await screen.findByText(/No movie totals/);
	await refresh();
	await screen.findByText('0');
	screen.getByText('Unavailable');
	await refresh();
	await screen.findByText(/Movie totals unavailable/);
	expect(screen.queryByText('private data')).toBeNull();
});

it('drops pending results and confirmation on account and day changes', async () => {
	const pending = Promise.withResolvers<unknown>();
	vi.mocked(api.get).mockReturnValueOnce(pending.promise).mockResolvedValueOnce([row]);
	const view = render(MovieTotals, { day, account });
	await refresh();
	await view.rerender({ day, account: 8 });
	pending.resolve([row]);
	await pending.promise;
	expect(screen.queryByText('2 min 3 s')).toBeNull();
	await refresh();
	await fireEvent.click(await screen.findByText('Withdraw movie totals'));
	await view.rerender({ day: '2026-02-02', account: 8 });
	expect(screen.queryByRole('button', { name: 'Confirm withdrawal' })).toBeNull();
	expect(screen.queryByText('2 min 3 s')).toBeNull();
	expect(api.post).not.toHaveBeenCalled();
});

it('clears totals and client details when the session switches behind an open page', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([row])
		.mockRejectedValueOnce({ status: 409 })
		.mockResolvedValueOnce([{ account_id: 8, id: 33, scopes: { movies: 1 } }]);
	render(MovieTotals, { day, account });
	await refresh();
	await screen.findByText('2 min 3 s');
	await refresh();
	await screen.findByText(/Movie totals unavailable/);
	expect(screen.queryByText('2 min 3 s')).toBeNull();
	expect(screen.queryByText('Withdraw movie totals')).toBeNull();
	await fireEvent.click(screen.getByText('Jellyfin connection'));
	await fireEvent.click(screen.getByRole('button', { name: 'Check movie pairing' }));
	expect(screen.queryByText(/Device no. 33/)).toBeNull();
	expect(screen.queryByText('2 min 3 s')).toBeNull();
});

it('shows partial viewing time and withdrawal details in Polish', async () => {
	document.documentElement.lang = 'pl';
	vi.mocked(api.get).mockResolvedValueOnce([row]);
	render(MovieTotals, { day, account });
	await fireEvent.click(screen.getByRole('button', { name: 'Odśwież dane o filmach' }));
	await screen.findByText('Zaobserwowane odtworzenia');
	screen.getByText('2 min 3 s');
	screen.getByText('Częściowy');
	await fireEvent.click(screen.getByText('Wycofaj dane o filmach'));
	await screen.findByText(/1 lut 2026/);
	expect(screen.queryByText(/2026-02-01/)).toBeNull();
	expect(api.post).not.toHaveBeenCalled();
});

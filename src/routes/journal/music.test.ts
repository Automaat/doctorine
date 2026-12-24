import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import MusicPanel from './MusicPanel.svelte';
import fixture from './music.fixture.json';
import { stubDialogs } from '$lib/testDialogs';
import { acts, choose } from './testing';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));
beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const row = fixture.aggregates[0];
const grant = { source: 'device', purpose: 'music', granted: true, revision: 1 };
const props = { account: fixture.account_id, day: row.day, consents: [grant] };
const path = '/api/sync/aggregates';
const menu = 'Listening options';
const names = async () => (await acts(menu)).items.map(({ name }) => name);
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
const click = async (name: string) => fireEvent.click(await screen.findByRole('button', { name }));

it('displays the client handoff, compares timed days and submits one owner correction', async () => {
	vi.mocked(api.get).mockResolvedValue([
		row,
		{ ...row, day: '2026-03-14', values: { skips: 1 } },
		{ ...row, day: '2026-03-13', values: { listening_seconds: 0 } },
		{ ...row, day: '2026-03-08', values: { listening_seconds: 65 } },
		{ family: 'music', day: '2026-03-02', revision: 2, withdrawn: true }
	]);
	render(MusicPanel, props);
	expect(api.get).not.toHaveBeenCalled();
	await click('Show listening time');
	expect(api.get).toHaveBeenCalledExactlyOnceWith(path, {
		signal: expect.any(AbortSignal),
		query: { family: 'music', from: '2026-03-02', to: row.day }
	});
	await screen.findByText('Listening');
	expect([fact('Listening'), fact('Plays'), fact('Skips')]).toEqual(['2 min', '2', '1']);
	screen.getByText('Only part of the day was recorded');
	screen.getByText('2 min · listening days 1/2 · partly recorded 3');
	screen.getByText('Week by week, +1 min');
	const corrected = { ...row, revision: 2, values: { listening_seconds: 0, skips: 1 } };
	vi.mocked(api.post).mockResolvedValue(corrected);
	await choose(menu, 'Correct');
	await fireEvent.input(screen.getByLabelText('Plays'), { target: { value: '' } });
	await fireEvent.input(screen.getByLabelText('Listening in minutes'), { target: { value: '0' } });
	await click('Save correction');
	await waitFor(() => expect(fact('Listening')).toBe('0 min'));
	expect([fact('Plays'), fact('Skips')]).toEqual(['no data', '1']);
	expect(api.post).toHaveBeenCalledWith(path, { account_id: 7, aggregate: corrected });
});

it('withdraws without consent and never offers to recreate a withdrawn day', async () => {
	vi.mocked(api.get).mockResolvedValue([{ ...row, values: { skips: 2 } }]);
	const withdrawn = { family: 'music', day: row.day, revision: 2, withdrawn: true };
	vi.mocked(api.post).mockResolvedValue(withdrawn);
	render(MusicPanel, { ...props, consents: [{ ...grant, granted: false }] });
	await click('Show listening time');
	await screen.findByText('Listening');
	expect([fact('Listening'), fact('Plays'), fact('Skips')]).toEqual(['no data', 'no data', '2']);
	expect(await names()).toEqual(['Withdraw']);
	await choose(menu, 'Withdraw');
	await click('Cancel');
	expect(api.post).not.toHaveBeenCalled();
	await choose(menu, 'Withdraw');
	await click('Withdraw totals');
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, { account_id: 7, aggregate: withdrawn });
	await screen.findByText('Totals for this day are withdrawn');
	expect(screen.queryByRole('button', { name: menu })).toBeNull();
});

it('keeps the exact seconds of a day whose minutes were not edited', async () => {
	vi.mocked(api.get).mockResolvedValue([row]);
	vi.mocked(api.post).mockResolvedValue({ ...row, revision: 2 });
	render(MusicPanel, props);
	await click('Show listening time');
	await screen.findByText('Listening');
	await choose(menu, 'Correct');
	await fireEvent.input(screen.getByLabelText('Skips'), { target: { value: '4' } });
	await click('Save correction');
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, {
		account_id: 7,
		aggregate: { ...row, revision: 2, values: { ...row.values, skips: 4 } }
	});
});

it('ignores a late response from a previous account', async () => {
	let resolve!: (rows: unknown) => void;
	vi.mocked(api.get)
		.mockReturnValueOnce(new Promise((done) => (resolve = done)))
		.mockResolvedValue([]);
	const view = render(MusicPanel, props);
	await click('Show listening time');
	await view.rerender({ ...props, account: 9 });
	await click('Show listening time');
	await screen.findByText('No listening totals for this day');
	resolve([row]);
	await Promise.resolve();
	await Promise.resolve();
	expect(screen.queryByRole('button', { name: menu })).toBeNull();
	screen.getByText('No listening totals for this day');
});

it('clears stale editing state after a rejected revision', async () => {
	vi.mocked(api.get).mockResolvedValue([row]);
	vi.mocked(api.post).mockRejectedValue(new Error());
	render(MusicPanel, props);
	await click('Show listening time');
	await screen.findByText('Listening');
	await choose(menu, 'Correct');
	await click('Save correction');
	await screen.findByText(/The change is not confirmed/);
	await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
	expect(screen.queryByText('Listening')).toBeNull();
});

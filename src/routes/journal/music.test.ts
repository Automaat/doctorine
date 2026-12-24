import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import MusicPanel from './MusicPanel.svelte';
import fixture from './music.fixture.json';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const row = fixture.aggregates[0];
const grant = { source: 'device', purpose: 'music', granted: true, revision: 1 };
const props = { account: fixture.account_id, day: row.day, consents: [grant] };
const path = '/api/sync/aggregates';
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
	await click('Show listening totals');
	expect(api.get).toHaveBeenCalledExactlyOnceWith(path, {
		signal: expect.any(AbortSignal),
		query: { family: 'music', from: '2026-03-02', to: row.day }
	});
	await screen.findByText('2 min 5 s · partial · Plays: 2 · Skips: 1');
	screen.getByText('2 min 5 s · Listening days: 1 / 2 timed · Partial days: 3');
	screen.getByText(/Change in recorded time: \+1 min 0 s/);
	const corrected = { ...row, revision: 2, values: { listening_seconds: 0, skips: 1 } };
	vi.mocked(api.post).mockResolvedValue(corrected);
	await click('Correct listening totals');
	await fireEvent.input(screen.getByLabelText('Plays'), { target: { value: '' } });
	await fireEvent.input(screen.getByLabelText('Listening seconds'), { target: { value: '0' } });
	await click('Save correction');
	await screen.findByText('0 min 0 s · partial · Plays: Unknown · Skips: 1');
	expect(api.post).toHaveBeenCalledWith(path, { account_id: 7, aggregate: corrected });
});

it('withdraws without consent and never offers to recreate a withdrawn day', async () => {
	vi.mocked(api.get).mockResolvedValue([{ ...row, values: { skips: 2 } }]);
	const withdrawn = { family: 'music', day: row.day, revision: 2, withdrawn: true };
	vi.mocked(api.post).mockResolvedValue(withdrawn);
	vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true);
	render(MusicPanel, { ...props, consents: [{ ...grant, granted: false }] });
	await click('Show listening totals');
	await screen.findByText('Unknown · partial · Plays: Unknown · Skips: 2');
	expect(screen.queryByText('Correct listening totals')).toBeNull();
	await click('Withdraw listening totals');
	expect(api.post).not.toHaveBeenCalled();
	await click('Withdraw listening totals');
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, { account_id: 7, aggregate: withdrawn });
	await screen.findByText('Listening totals withdrawn.');
	expect(screen.queryByText('Withdraw listening totals')).toBeNull();
});

it('ignores a late response from a previous account', async () => {
	let resolve!: (rows: unknown) => void;
	vi.mocked(api.get)
		.mockReturnValueOnce(new Promise((done) => (resolve = done)))
		.mockResolvedValue([]);
	const view = render(MusicPanel, props);
	await click('Show listening totals');
	await view.rerender({ ...props, account: 9 });
	await click('Show listening totals');
	await screen.findByText('No listening totals for this day.');
	resolve([row]);
	await Promise.resolve();
	await Promise.resolve();
	expect(screen.queryByText('Correct listening totals')).toBeNull();
	screen.getByText('No listening totals for this day.');
});

it('clears stale editing state after a rejected revision', async () => {
	vi.mocked(api.get).mockResolvedValue([row]);
	vi.mocked(api.post).mockRejectedValue(new Error());
	render(MusicPanel, props);
	await click('Show listening totals');
	await click('Correct listening totals');
	await click('Save correction');
	await screen.findByText(/Change unconfirmed/);
	expect(screen.queryByText('Save correction')).toBeNull();
});

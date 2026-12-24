import { toast } from '@smykla-skalski/sui';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import { api } from './apiClient';
import { stubDialogs } from './testDialogs';
import WithingsSettings from './WithingsSettings.svelte';

vi.mock('./apiClient', () => ({ api: { get: vi.fn(), post: vi.fn(), del: vi.fn() } }));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));
const complete = { title: 'Withings sync complete' };
beforeAll(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

it('syncs only on request, reports skipped groups and confirms deletion', async () => {
	const connected = { available: true, connected: true };
	vi.mocked(api.get)
		.mockResolvedValueOnce(connected)
		.mockResolvedValueOnce({ ...connected, incomplete: 2 })
		.mockResolvedValueOnce({ available: true, connected: false });
	vi.mocked(api.del).mockResolvedValue({ revoked: true });
	render(WithingsSettings);
	const sync = await screen.findByText('Sync blood pressure');
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(sync);
	await screen.findByText(/skipped 2 incomplete readings/);
	expect(api.post).toHaveBeenCalledWith('/api/withings/sync');
	await fireEvent.click(screen.getByText('Disconnect Withings'));
	expect(api.del).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Disconnect and remove readings'));
	await screen.findByText('Connect Withings');
	expect(api.del).toHaveBeenCalledWith('/api/withings');
});

it('offers to resume large imports without announcing completion early', async () => {
	const connected = { available: true, connected: true };
	vi.mocked(api.get)
		.mockResolvedValueOnce(connected)
		.mockResolvedValueOnce({ ...connected, more: true })
		.mockResolvedValueOnce(connected);
	render(WithingsSettings);
	await fireEvent.click(await screen.findByText('Sync blood pressure'));
	const resume = await screen.findByText('Continue sync');
	expect(toast).not.toHaveBeenCalled();
	await fireEvent.click(resume);
	await waitFor(() => expect(toast).toHaveBeenCalledExactlyOnceWith(complete));
	expect(api.post).toHaveBeenCalledTimes(2);
});

it('allows removal after disabled configuration and flags outstanding revocation', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce({ available: false, connected: true })
		.mockResolvedValueOnce({ available: false, connected: false });
	vi.mocked(api.del).mockResolvedValue({ revoked: false });
	render(WithingsSettings);
	await fireEvent.click(await screen.findByText('Disconnect Withings'));
	expect(screen.queryByText('Sync blood pressure')).toBeNull();
	await fireEvent.click(screen.getByText('Disconnect and remove readings'));
	await waitFor(() => expect(screen.getByText(/Revoke Doctorine access/)).toBeTruthy());
});

it('says why a refused authorization came back and offers the steps again', async () => {
	history.replaceState(null, '', '?withings=failed');
	vi.mocked(api.get).mockResolvedValue({ available: true, connected: false });
	render(WithingsSettings);
	await screen.findByText('Connect Withings');
	screen.getByText(/Withings authorization failed/);
	expect(api.post).not.toHaveBeenCalled();
	history.replaceState(null, '', '/');
});

it('says what is missing when the server has no Withings keys', async () => {
	vi.mocked(api.get).mockResolvedValue({ available: false, connected: false });
	render(WithingsSettings);
	await screen.findByText('Withings is not set up on the server');
	expect(screen.queryByRole('button', { name: 'Connect Withings' })).toBeNull();
});

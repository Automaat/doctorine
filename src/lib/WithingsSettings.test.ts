import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from './apiClient';
import WithingsSettings from './WithingsSettings.svelte';

vi.mock('./apiClient', () => ({ api: { get: vi.fn(), post: vi.fn(), del: vi.fn() } }));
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
	await screen.findByText(/skipped 2/);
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
	expect(screen.queryByText('Withings sync complete.')).toBeNull();
	await fireEvent.click(resume);
	await screen.findByText('Withings sync complete.');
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

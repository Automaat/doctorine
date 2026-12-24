// @vitest-environment-options {"url":"https://doctorine.test"}
import { toast } from '@smykla-skalski/sui';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import { api } from './apiClient';
import HealthExportSettings from './HealthExportSettings.svelte';
import { stubDialogs } from './testDialogs';

vi.mock('./apiClient', () => ({ api: { get: vi.fn(), post: vi.fn(), del: vi.fn() } }));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));
beforeAll(stubDialogs);
const empty = { timezone: 'UTC', metrics: null, active: false, last_sync: null, expires_at: null };
const active = {
	...empty,
	metrics: ['step_count'],
	active: true,
	expires_at: '2026-03-01T12:00:00Z'
};

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

it('issues only selected metrics and removes the secret on revocation', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce(empty)
		.mockResolvedValueOnce({ ...active, active: false });
	vi.mocked(api.post).mockResolvedValueOnce({ ...active, token: 'synthetic' });
	render(HealthExportSettings);
	await fireEvent.click(await screen.findByRole('button', { name: 'Create a key' }));
	const issue = await screen.findByRole('button', { name: 'Create phone key' });
	expect(issue.hasAttribute('disabled')).toBe(true);
	await fireEvent.click(screen.getByLabelText('Steps'));
	await fireEvent.click(issue);
	await screen.findByDisplayValue('Bearer synthetic');
	expect(api.post).toHaveBeenCalledWith('/api/health-export/settings', {
		metrics: ['step_count'],
		timezone: 'UTC'
	});
	await fireEvent.click(screen.getByRole('button', { name: 'Done' }));
	expect(screen.queryByDisplayValue('Bearer synthetic')).toBeNull();
	await fireEvent.click(screen.getByText('Disconnect the phone'));
	expect(api.del).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Revoke the key'));
	await waitFor(() =>
		expect(toast).toHaveBeenLastCalledWith({ title: 'Phone disconnected, imported data kept' })
	);
	expect(api.del).toHaveBeenCalledWith('/api/health-export/token');
	expect(screen.queryByDisplayValue('Bearer synthetic')).toBeNull();
});

it('requires confirmation before deleting the phone source', async () => {
	vi.mocked(api.get).mockResolvedValueOnce(active).mockResolvedValueOnce(empty);
	render(HealthExportSettings);
	await fireEvent.click(await screen.findByText('Delete phone data'));
	await screen.findByText('Delete phone data?');
	await fireEvent.click(screen.getAllByRole('button', { name: 'Cancel' })[0]);
	expect(api.del).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Delete phone data'));
	await fireEvent.click(await screen.findByText('Delete data'));
	await waitFor(() =>
		expect(toast).toHaveBeenLastCalledWith({ title: 'Health Auto Export data deleted' })
	);
	expect(api.del).toHaveBeenCalledWith('/api/health-export/settings');
});

it('asks before closing a key that was not copied', async () => {
	vi.mocked(api.get).mockResolvedValueOnce(empty);
	vi.mocked(api.post).mockResolvedValueOnce({ ...active, token: 'synthetic' });
	const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true);
	render(HealthExportSettings);
	await fireEvent.click(await screen.findByRole('button', { name: 'Create a key' }));
	await fireEvent.click(screen.getByLabelText('Sleep'));
	await fireEvent.click(screen.getByRole('button', { name: 'Create phone key' }));
	await screen.findByDisplayValue('Bearer synthetic');
	await fireEvent.click(screen.getByRole('button', { name: 'Close' }));
	screen.getByDisplayValue('Bearer synthetic');
	await fireEvent.click(screen.getByRole('button', { name: 'Close' }));
	expect(screen.queryByDisplayValue('Bearer synthetic')).toBeNull();
	expect(confirm).toHaveBeenCalledTimes(2);
});

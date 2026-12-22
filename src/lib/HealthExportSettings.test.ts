// @vitest-environment-options {"url":"https://doctorine.test"}
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from './apiClient';
import HealthExportSettings from './HealthExportSettings.svelte';

vi.mock('./apiClient', () => ({ api: { get: vi.fn(), post: vi.fn(), del: vi.fn() } }));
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
	const issue = await screen.findByRole('button', { name: /Create phone token/ });
	expect(issue.hasAttribute('disabled')).toBe(true);
	await fireEvent.click(screen.getByLabelText('Step Count'));
	await fireEvent.click(issue);
	await screen.findByDisplayValue('Bearer synthetic');
	expect(api.post).toHaveBeenCalledWith('/api/health-export/settings', {
		metrics: ['step_count'],
		timezone: 'UTC'
	});
	await fireEvent.click(screen.getByText('Revoke phone token'));
	await screen.findByText(/Phone token revoked/);
	expect(api.del).toHaveBeenCalledWith('/api/health-export/token');
	expect(screen.queryByDisplayValue('Bearer synthetic')).toBeNull();
});

it('requires confirmation before deleting the phone source', async () => {
	vi.mocked(api.get).mockResolvedValueOnce(active).mockResolvedValueOnce(empty);
	render(HealthExportSettings);
	await fireEvent.click(await screen.findByText('Delete phone source'));
	await fireEvent.click(screen.getByText('Cancel'));
	expect(api.del).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Delete phone source'));
	await fireEvent.click(screen.getByText('Confirm deletion'));
	await screen.findByText('Health Auto Export data deleted.');
	expect(api.del).toHaveBeenCalledWith('/api/health-export/settings');
});

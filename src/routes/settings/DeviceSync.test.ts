import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import DeviceSync from './DeviceSync.svelte';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));

const consent = [
	{ source: 'doctorine', purpose: 'journal', revision: 3, granted: true },
	{ source: 'device', purpose: 'work', revision: 7, granted: true }
];
const grant = {
	id: 5,
	account_id: 1,
	scopes: { journal: 3, work: 7 },
	token: 'synthetic-key'
};

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

async function pair() {
	vi.mocked(api.post).mockResolvedValue(grant);
	render(DeviceSync, { account: 1 });
	await fireEvent.click(await screen.findByLabelText('Structured journal entries'));
	await fireEvent.click(screen.getByLabelText('Work and hobby totals'));
	await fireEvent.click(screen.getByText('Approve client'));
	await screen.findByText('synthetic-key');
	expect(api.post).toHaveBeenCalledWith('/api/sync/clients', {
		account_id: 1,
		scopes: grant.scopes
	});
}

it('keeps the approved revisions separate from changing live consent', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce(consent)
		.mockResolvedValueOnce([grant])
		.mockResolvedValueOnce([{ ...consent[0], revision: 5 }, consent[1]]);
	await pair();
	await screen.findByText('Structured journal entries · revision 3 · consent changed, pair again');
	screen.getByText('Structured journal entries · revision 3');
	expect(screen.getAllByText('Work and hobby totals · revision 7')).toHaveLength(2);
	await fireEvent.click(screen.getByText('Hide key'));
	expect(screen.queryByText('synthetic-key')).toBeNull();
	screen.getByText('Work and hobby totals · revision 7');
});

it('pairs pressure independently and keeps the approved revision when consent changes', async () => {
	const pressure = { source: 'device', purpose: 'pressure', revision: 5, granted: true };
	const client = { id: 8, account_id: 1, scopes: { pressure: 5 } };
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([...consent, pressure])
		.mockResolvedValueOnce([client])
		.mockResolvedValueOnce([...consent, { ...pressure, revision: 7 }]);
	vi.mocked(api.post).mockResolvedValue({ ...client, token: 'synthetic-pressure-key' });
	render(DeviceSync, { account: 1 });
	const label = 'Blood pressure and associated pulse';
	const checkbox = await screen.findByLabelText<HTMLInputElement>(label);
	expect(checkbox.checked).toBe(false);
	await fireEvent.click(checkbox);
	await fireEvent.click(screen.getByText('Approve client'));
	await screen.findByText('synthetic-pressure-key');
	expect(api.post).toHaveBeenCalledWith('/api/sync/clients', {
		account_id: 1,
		scopes: { pressure: 5 }
	});
	screen.getByText(label + ' · revision 5');
	await fireEvent.click(screen.getByText('Hide key'));
	await screen.findByText(label + ' · revision 5 · consent changed, pair again');
	expect(screen.queryByText(label + ' · revision 7')).toBeNull();
});

it('keeps HealthKit scopes independent and shows each approved type’s own cursor', async () => {
	const steps = { source: 'device', purpose: 'healthkit_steps', revision: 3, granted: true };
	const sleep = { ...steps, purpose: 'healthkit_sleep', revision: 5 };
	const monitor = { ...steps, purpose: 'pressure' };
	const client = {
		id: 8,
		account_id: 1,
		scopes: { healthkit_steps: 3, healthkit_sleep: 5 },
		cursor: 0,
		healthkit: { healthkit_steps: { cursor: 9, last_sync: '2026-01-02T03:00:00Z' } }
	};
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([...consent, steps, sleep, monitor])
		.mockResolvedValueOnce([client])
		.mockResolvedValueOnce([...consent, { ...steps, revision: 7 }, sleep, monitor]);
	vi.mocked(api.post).mockResolvedValue({ ...client, token: 'synthetic-health-key' });
	render(DeviceSync, { account: 1 });
	const checkbox = await screen.findByLabelText<HTMLInputElement>('HealthKit · Steps');
	expect(checkbox.checked).toBe(false);
	const journal = screen.getByLabelText<HTMLInputElement>('Structured journal entries');
	await fireEvent.click(journal);
	expect(checkbox.disabled).toBe(true);
	await fireEvent.click(journal);
	await fireEvent.click(checkbox);
	expect(journal.disabled).toBe(true);
	expect(
		screen.getByLabelText<HTMLInputElement>('Blood pressure and associated pulse').disabled
	).toBe(true);
	await fireEvent.click(screen.getByLabelText('HealthKit · Time asleep'));
	await fireEvent.click(screen.getByText('Approve client'));
	await screen.findByText('synthetic-health-key');
	expect(api.post).toHaveBeenCalledWith('/api/sync/clients', {
		account_id: 1,
		scopes: client.scopes
	});
	await fireEvent.click(screen.getByText('Hide key'));
	await screen.findByText('HealthKit · Steps · revision 3 · consent changed, pair again');
	screen.getByText(/Last sync .* · Cursor 9/);
	expect(screen.getAllByText('Last sync never · Cursor 0')).toHaveLength(1);
});

it('preserves the approved revisions in the handoff if refresh fails', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce(consent)
		.mockRejectedValueOnce(new Error('offline'));
	await pair();
	await screen.findByText(/Cannot refresh device settings/);
	screen.getByText('Structured journal entries · revision 3');
	screen.getByText('Work and hobby totals · revision 7');
	screen.getByText('Consent status unavailable.');
});

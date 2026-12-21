import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from './apiClient';
import ReminderSettings from './ReminderSettings.svelte';

vi.mock('./apiClient', () => ({ api: { get: vi.fn(), post: vi.fn(), del: vi.fn() } }));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

const disabled = {
	available: true,
	enabled: false,
	registered: false,
	timezone: 'Europe/Warsaw',
	mute_dates: false,
	mute_recap: false,
	snooze_until: ''
};

it('requires explicit enrollment and clears the private ID after enrollment', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce(disabled)
		.mockResolvedValueOnce({ ...disabled, registered: true, enabled: true, mute_recap: true })
		.mockResolvedValueOnce(disabled);
	render(ReminderSettings);
	const input = await screen.findByLabelText(/private chat ID/);
	expect(input.hasAttribute('required')).toBe(true);
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.input(input, { target: { value: '4242' } });
	await fireEvent.click(screen.getByLabelText('Mute Sunday recap'));
	await fireEvent.click(screen.getByText('Verify and enable reminders'));
	await screen.findByText('Save reminders');
	expect(api.post).toHaveBeenCalledWith('/api/reminders', {
		chat_id: '4242',
		snooze_until: '',
		mute_dates: false,
		mute_recap: true
	});
	expect(screen.queryByDisplayValue('4242')).toBeNull();
	await fireEvent.click(screen.getByText('Disable reminders'));
	await screen.findByText('Reminders disabled.');
	expect(api.del).toHaveBeenCalledWith('/api/reminders');
});

it('allows revocation while delivery is paused without offering a new destination', async () => {
	vi.mocked(api.get).mockResolvedValue({ ...disabled, available: false, registered: true });
	render(ReminderSettings);
	await screen.findByText('Disable reminders');
	expect(screen.queryByLabelText(/private chat ID/)).toBeNull();
	await fireEvent.click(screen.getByText('Disable reminders'));
	await waitFor(() => expect(api.del).toHaveBeenCalledWith('/api/reminders'));
	expect(api.post).not.toHaveBeenCalled();
});

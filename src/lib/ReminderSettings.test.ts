import { toast } from '@smykla-skalski/sui';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import { api } from './apiClient';
import ReminderSettings from './ReminderSettings.svelte';
import { stubDialogs } from './testDialogs';

vi.mock('./apiClient', () => ({ api: { get: vi.fn(), post: vi.fn(), del: vi.fn() } }));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));

beforeAll(stubDialogs);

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
	await fireEvent.click(await screen.findByText('Turn on reminders'));
	const input = await screen.findByLabelText(/private chat ID/);
	expect(input.hasAttribute('required')).toBe(true);
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.input(input, { target: { value: '4242' } });
	await fireEvent.click(screen.getByLabelText('Mute Sunday recap'));
	await fireEvent.click(screen.getByText('Verify and enable reminders'));
	await screen.findByText('Change reminders');
	screen.getByText(/On, .*without the Sunday recap/);
	expect(api.post).toHaveBeenCalledWith('/api/reminders', {
		chat_id: '4242',
		snooze_until: '',
		mute_dates: false,
		mute_recap: true
	});
	expect(screen.queryByDisplayValue('4242')).toBeNull();
	await fireEvent.click(screen.getByText('Disable reminders'));
	await waitFor(() => expect(toast).toHaveBeenLastCalledWith({ title: 'Reminders disabled' }));
	expect(api.del).toHaveBeenCalledWith('/api/reminders');
});

it('allows revocation while delivery is paused without offering a new destination', async () => {
	vi.mocked(api.get).mockResolvedValue({ ...disabled, available: false, registered: true });
	render(ReminderSettings);
	await screen.findByText('Disable reminders');
	expect(screen.queryByText(/(Turn on|Change) reminders/)).toBeNull();
	screen.getByText(/Paused/);
	await fireEvent.click(screen.getByText('Disable reminders'));
	await waitFor(() => expect(api.del).toHaveBeenCalledWith('/api/reminders'));
	expect(api.post).not.toHaveBeenCalled();
});

it('keeps the form and says so when a change cannot be confirmed', async () => {
	vi.mocked(api.get).mockResolvedValue({ ...disabled, registered: true, enabled: true });
	vi.mocked(api.post).mockRejectedValue(new Error('private detail'));
	render(ReminderSettings);
	await fireEvent.click(await screen.findByText('Change reminders'));
	expect(screen.queryByLabelText(/private chat ID/)).toBeNull();
	await fireEvent.input(screen.getByLabelText(/Snooze until/), { target: { value: '2027-01-03' } });
	await fireEvent.click(screen.getByText('Save reminders'));
	await screen.findAllByText(/Cannot confirm the change/);
	expect(screen.queryByText('private detail')).toBeNull();
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/reminders', {
		chat_id: '',
		snooze_until: '2027-01-03',
		mute_dates: false,
		mute_recap: false
	});
	expect(screen.getByLabelText<HTMLInputElement>(/Snooze until/).value).toBe('2027-01-03');
});

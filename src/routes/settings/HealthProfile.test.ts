import { toast } from '@smykla-skalski/sui';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import HealthProfile from './HealthProfile.svelte';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));

const empty = {
	diet: '',
	alcohol: '',
	activity: '',
	mobility: '',
	exclusions: null,
	goals: null,
	devices: null
};
const endpoint = '/api/account/profile';
const button = (name: string) => screen.getByRole('button', { name });
const box = (name: string) => screen.getByRole<HTMLInputElement>('checkbox', { name });
const said = (title: string) => waitFor(() => expect(toast).toHaveBeenLastCalledWith({ title }));

beforeAll(stubDialogs);

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	vi.resetAllMocks();
});

describe('Health profile', () => {
	it('keeps devices unspecified when a selection is undone', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 1, profile: { ...empty } });
		vi.mocked(api.post).mockResolvedValue({ id: 1, profile: { ...empty } });
		render(HealthProfile, { userId: 1 });
		const bike = await screen.findByRole('checkbox', { name: 'Bicycle' });
		await fireEvent.click(bike);
		await fireEvent.click(bike);
		await fireEvent.click(button('Save profile'));
		await said('Profile saved');
		expect(api.post).toHaveBeenCalledExactlyOnceWith(endpoint, { id: 1, profile: empty });
	});

	it('keeps unspecified, explicit none and selected answers separate during edits', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 1, profile: { ...empty, goals: ['walking'] } });
		const profile = { ...empty, alcohol: 'abstinent', exclusions: ['caffeine'], devices: [] };
		vi.mocked(api.post).mockResolvedValue({ id: 1, profile });
		render(HealthProfile, { userId: 1 });
		await screen.findByText('Save profile');
		expect(api.get).toHaveBeenCalledWith(endpoint);
		expect(box('Walking').checked).toBe(true);
		const devices = within(screen.getByRole('group', { name: 'What equipment do you have?' }));
		for (const device of devices.getAllByRole<HTMLInputElement>('checkbox'))
			expect(device.checked).toBe(false);
		await fireEvent.click(box('No equipment'));
		await fireEvent.click(box('Walking'));
		await fireEvent.change(screen.getByLabelText('Alcohol'), { target: { value: 'abstinent' } });
		await fireEvent.click(box('Caffeine'));
		await fireEvent.click(button('Save profile'));
		await said('Profile saved');
		expect(api.post).toHaveBeenCalledExactlyOnceWith(endpoint, { id: 1, profile });
		expect(box('No equipment').checked).toBe(true);
	});

	it('treats “none of these” and a chosen item as answers that replace each other', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 1, profile: { ...empty, devices: [] } });
		vi.mocked(api.post).mockResolvedValue({ id: 1, profile: empty });
		render(HealthProfile, { userId: 1 });
		await screen.findByText('Save profile');
		const sent = async (devices: string[] | null) => {
			await fireEvent.click(button('Save profile'));
			await waitFor(() =>
				expect(api.post).toHaveBeenLastCalledWith(endpoint, {
					id: 1,
					profile: { ...empty, devices }
				})
			);
			await waitFor(() =>
				expect(button('Save profile').getAttribute('aria-busy')).not.toBe('true')
			);
		};
		await fireEvent.click(box('Weights'));
		expect(box('No equipment').checked).toBe(false);
		await sent(['weights']);
		await fireEvent.click(box('Bicycle'));
		await fireEvent.click(box('No equipment'));
		expect(box('Bicycle').checked).toBe(false);
		await sent([]);
		await fireEvent.click(box('No equipment'));
		await fireEvent.click(box('No equipment'));
		expect(box('No equipment').checked).toBe(false);
		await sent(null);
	});

	it('confirms clearing and keeps the previous answers when the save fails', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 2, profile: { ...empty, diet: 'vegan' } });
		vi.mocked(api.post)
			.mockRejectedValueOnce(new Error('sensitive'))
			.mockResolvedValue({ id: 2, profile: empty });
		render(HealthProfile, { userId: 2 });
		const clear = await screen.findByText('Clear profile');
		await fireEvent.click(clear);
		expect(api.post).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByText('Clear answers'));
		await screen.findAllByText(/Could not save/);
		expect(screen.queryByText(/sensitive/)).toBeNull();
		expect(screen.getByLabelText<HTMLSelectElement>('Diet').value).toBe('vegan');
		await fireEvent.click(screen.getByText('Clear answers'));
		await said('Profile cleared');
		expect(api.post).toHaveBeenLastCalledWith(endpoint, { id: 2, profile: {} });
		expect(screen.getByLabelText<HTMLSelectElement>('Diet').value).toBe('');
	});

	it('does not render a profile from another session', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 2, profile: { ...empty, diet: 'vegan' } });
		render(HealthProfile, { userId: 1 });
		await screen.findByText(/Cannot load/);
		expect(screen.queryByText('Save profile')).toBeNull();
	});
});

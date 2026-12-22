import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import HealthProfile from './HealthProfile.svelte';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));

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
		const bike = await screen.findByRole('button', { name: 'Bicycle' });
		await fireEvent.click(bike);
		await fireEvent.click(bike);
		await fireEvent.click(button('Save profile'));
		await screen.findByText('Profile saved.');
		expect(api.post).toHaveBeenCalledExactlyOnceWith(endpoint, { id: 1, profile: empty });
	});

	it('keeps unspecified, explicit none and selected answers separate during edits', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 1, profile: { ...empty, goals: ['walking'] } });
		const profile = { ...empty, alcohol: 'abstinent', exclusions: ['caffeine'], devices: [] };
		vi.mocked(api.post).mockResolvedValue({ id: 1, profile });
		render(HealthProfile, { userId: 1 });
		await screen.findByText('Save profile');
		expect(api.get).toHaveBeenCalledWith(endpoint);
		expect(button('Walking').getAttribute('aria-pressed')).toBe('true');
		const devices = within(screen.getByRole('group', { name: 'Available devices and equipment' }));
		expect(
			devices.getByRole('button', { name: 'Not specified' }).getAttribute('aria-pressed')
		).toBe('true');
		await fireEvent.click(devices.getByRole('button', { name: 'None' }));
		await fireEvent.click(
			within(screen.getByRole('group', { name: 'Training goals' })).getByText('Not specified')
		);
		await fireEvent.change(screen.getByLabelText('Alcohol'), { target: { value: 'abstinent' } });
		await fireEvent.click(button('Caffeine'));
		await fireEvent.click(button('Save profile'));
		await screen.findByText('Profile saved.');
		expect(api.post).toHaveBeenCalledExactlyOnceWith(endpoint, { id: 1, profile });
		expect(devices.getByRole('button', { name: 'None' }).getAttribute('aria-pressed')).toBe('true');
	});

	it('confirms clearing and keeps the previous answers when the save fails', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 2, profile: { ...empty, diet: 'vegan' } });
		vi.mocked(api.post)
			.mockRejectedValueOnce(new Error('sensitive'))
			.mockResolvedValue({ id: 2, profile: empty });
		vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true);
		render(HealthProfile, { userId: 2 });
		const clear = await screen.findByText('Clear profile');
		await fireEvent.click(clear);
		expect(api.post).not.toHaveBeenCalled();
		await fireEvent.click(clear);
		await screen.findByText(/Could not save/);
		expect(screen.queryByText(/sensitive/)).toBeNull();
		expect(screen.getByDisplayValue('Vegan')).toBeTruthy();
		await fireEvent.click(clear);
		await screen.findByText('Profile cleared.');
		expect(api.post).toHaveBeenLastCalledWith(endpoint, { id: 2, profile: {} });
		expect(screen.queryByDisplayValue('Vegan')).toBeNull();
	});

	it('does not render a profile from another session', async () => {
		vi.mocked(api.get).mockResolvedValue({ id: 2, profile: { ...empty, diet: 'vegan' } });
		render(HealthProfile, { userId: 1 });
		await screen.findByText(/Cannot load/);
		expect(screen.queryByText('Save profile')).toBeNull();
	});
});

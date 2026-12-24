import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import EveningForm from './EveningForm.svelte';
import { eveningState } from './evening';
import { localTime, type Entry } from './journal';
import { rate, rated } from './testing';

vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn() }, ApiError: class extends Error {} }));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});
const day = localTime(new Date()).slice(0, 10);
const account = 7;
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
function open(history: Entry[] = []) {
	render(EveningForm, { account, day, ...eveningState(day, history) });
}
it('offers a single optional answer and reopens it as a correction', async () => {
	open();
	expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Save summary' }).disabled).toBe(
		true
	);
	await click('Calm');
	await click('Save summary');
	await screen.findByText('Summary saved');
	const { entry } = vi.mocked(api.post).mock.calls[0][1] as { entry: Entry };
	expect(JSON.parse(JSON.stringify(entry.evening))).toEqual({ emotions: ['calm'] });
	expect(entry).toMatchObject({ revision: 1, source: 'doctorine', kind: 'evening', scores: {} });
	cleanup();
	open([entry]);
	expect(screen.getByRole('button', { name: 'Calm' }).getAttribute('aria-pressed')).toBe('true');
	await rate('Evening mood', 4);
	await click('Save changes');
	await waitFor(() =>
		expect(api.post).toHaveBeenLastCalledWith('/api/journal', {
			account_id: 7,
			entry: expect.objectContaining({
				revision: 2,
				client_id: entry.client_id,
				observed_at: entry.observed_at,
				scores: { mood: 4 }
			})
		})
	);
});
it('limits emotions to two, makes Nothing unusual exclusive and keeps omitted values missing', async () => {
	open();
	await click('Calm');
	await click('Joy');
	expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Anger' }).disabled).toBe(true);
	await click('Joy');
	await click('Anger');
	expect(rated('Evening energy')).toBeUndefined();
	await fireEvent.click(screen.getByText('More details'));
	await click('Apathy');
	await click('Nothing unusual');
	await click('Racing thoughts');
	await click('Sleep');
	await fireEvent.input(screen.getByLabelText('Your day in one sentence'), {
		target: { value: '  Quiet day  ' }
	});
	await click('Save summary');
	expect(api.post).toHaveBeenCalledWith('/api/journal', {
		account_id: 7,
		entry: expect.objectContaining({
			evening: {
				emotions: ['calm', 'anger'],
				signals: ['racing'],
				influences: ['sleep'],
				note: 'Quiet day'
			}
		})
	});
});
it('does not resurface withdrawn answers', () => {
	const client_id = 'evening.' + day + '.0';
	const entry: Entry = {
		client_id,
		source: 'doctorine',
		revision: 1,
		observed_at: day + 'T20:30:00Z',
		kind: 'evening',
		evening: { note: 'withdrawn' }
	};
	expect(
		eveningState(day, [entry, { ...entry, evening: undefined, revision: 2, withdrawn: true }])
	).toEqual({ existing: undefined, clientID: 'evening.' + day + '.1' });
});

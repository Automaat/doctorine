import { afterEach, beforeAll, it, expect, vi } from 'vitest';
import { cleanup, render, screen, fireEvent } from '@testing-library/svelte';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import Calendar from './Calendar.svelte';
import synthetic from './synthetic.json';

vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn(), get: vi.fn() } }));
beforeAll(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});
const click = async (name: string) => fireEvent.click(await screen.findByRole('button', { name }));

it('shows only dedicated clients for this owner and the active calendar grant', async () => {
	const client = {
		id: 3,
		account_id: 7,
		scopes: { calendar: 4 },
		cursor: 0,
		expires_at: '2099-01-01T10:00:00.500Z'
	};
	vi.mocked(api.get)
		.mockResolvedValueOnce([{ source: 'device', purpose: 'calendar', granted: true, revision: 4 }])
		.mockResolvedValueOnce([
			client,
			{ ...client, id: 4, account_id: 8 },
			{ ...client, id: 5, scopes: { calendar: 3 } },
			{ ...client, id: 6, scopes: { calendar: 4, work: 2 } },
			{ ...client, id: 7, revoked_at: '2026-03-01' }
		]);
	render(Calendar, { account: 7 });
	await click('Show the numbers for the Mac');
	await screen.findByText('2099-01-01T10:00:00Z');
	const facts = [...document.querySelectorAll('dl > div')].map((fact) => [
		fact.querySelector('dt')!.textContent,
		fact.querySelector('dd')!.textContent.trim()
	]);
	expect(facts).toEqual([
		['Account number', '7'],
		['Device number', '3'],
		['Consent version', '4'],
		['Position', '0'],
		['Key expires (UTC)', '2099-01-01T10:00:00Z']
	]);
});

it('reviews the Mac adapter fixture on demand, distinguishes unknown from zero and confirms a withdrawal', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce(synthetic)
		.mockResolvedValueOnce({ id: 7 })
		.mockResolvedValueOnce([{ day: synthetic[0].day, revision: 2, withdrawn: true }])
		.mockResolvedValueOnce({ id: 7 });
	render(Calendar, { account: 7 });
	expect(api.get).not.toHaveBeenCalled();
	await fireEvent.input(screen.getByLabelText('From'), { target: { value: '2026-03-08' } });
	await fireEvent.input(screen.getByLabelText('Through'), { target: { value: '2026-03-09' } });
	await click('Show days');
	await screen.findByText('2 meetings, busy time: 2 h');
	expect(api.get).toHaveBeenCalledWith('/api/sync/aggregates', {
		query: { family: 'calendar', from: '2026-03-08', to: '2026-03-09' }
	});
	expect(screen.getByText('0 meetings, busy time: 1 h')).toBeTruthy();
	expect(screen.getByText('Day off: no, workday: yes')).toBeTruthy();
	expect(screen.getByText('Day off: unknown, workday: unknown')).toBeTruthy();
	await click('Withdraw 8 Mar 2026');
	expect(api.post).not.toHaveBeenCalled();
	await click('Withdraw day');
	await screen.findByText('Withdrawn');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/sync/aggregates', {
		account_id: 7,
		aggregate: { family: 'calendar', day: '2026-03-08', revision: 2, withdrawn: true }
	});
});

it('hides data across owner changes and distinguishes empty dates from an unavailable request', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce({ id: 7 })
		.mockResolvedValueOnce(synthetic)
		.mockResolvedValueOnce({ id: 8 });
	render(Calendar, { account: 7 });
	await click('Show days');
	await screen.findByText(/No saved days/);
	await click('Show days');
	await screen.findByText(/Calendar update unconfirmed/);
	expect(screen.queryByText(/2 meetings/)).toBeNull();
	expect(screen.queryByText(/No saved days/)).toBeNull();
});

import { afterEach, it, expect, vi } from 'vitest';
import { cleanup, render, screen, fireEvent } from '@testing-library/svelte';
import { api } from '$lib/apiClient';
import Calendar from './Calendar.svelte';
import synthetic from './synthetic.json';

vi.mock('$lib/apiClient', () => ({ api: { post: vi.fn(), get: vi.fn() } }));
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
	await click('Show active calendar-only clients');
	await screen.findByText(
		/Client #3 · Consent revision 4 · Cursor 0 · Expires 2099-01-01T10:00:00Z/
	);
	expect(screen.getAllByText(/Client #/)).toHaveLength(1);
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
	await click('Review totals');
	await screen.findByText(/Meetings 2 · Busy seconds 7200/);
	expect(api.get).toHaveBeenCalledWith('/api/sync/aggregates', {
		query: { family: 'calendar', from: '2026-03-08', to: '2026-03-09' }
	});
	expect(screen.getByText(/Meetings 0 · Busy seconds 3600/)).toBeTruthy();
	expect(screen.getByText('Leave No · Workday Yes')).toBeTruthy();
	expect(screen.getByText('Leave Unknown · Workday Unknown')).toBeTruthy();
	await click('Withdraw 2026-03-08');
	expect(api.post).not.toHaveBeenCalled();
	await click('Confirm withdrawal');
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
	await click('Review totals');
	await screen.findByText(/No saved calendar totals/);
	await click('Review totals');
	await screen.findByText(/Calendar update unconfirmed/);
	expect(screen.queryByText(/Meetings 2/)).toBeNull();
	expect(screen.queryByText(/No saved calendar totals/)).toBeNull();
});

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { stubDialogs } from '$lib/testDialogs';

const { invalidateAll, client, url } = vi.hoisted(() => ({
	invalidateAll: vi.fn(),
	client: { get: vi.fn(), post: vi.fn(), del: vi.fn() },
	url: { current: '' }
}));
vi.mock('$app/navigation', () => ({ invalidateAll }));
vi.mock('$app/state', () => ({
	page: {
		get url() {
			return new URL(`https://example.test/settings/account${url.current}`);
		}
	}
}));
vi.mock('$lib/apiClient', () => ({ api: client }));

import Page from './+page.svelte';
import { load } from './+page';

const user = { id: 7, username: 'test', name: 'Test', isAdmin: false };
const token = {
	id: 3,
	name: 'Coach',
	scope: 'read' as const,
	expires_at: null,
	last_used_at: null,
	created_at: '2026-01-01T00:00:00Z'
};
const button = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name });
const show = (tokens = [token]) => render(Page, { props: { data: { user, tokens } } });

beforeAll(stubDialogs);
beforeEach(() => (url.current = ''));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

describe('account page load', () => {
	it('loads tokens through the api client', async () => {
		client.get.mockResolvedValue([token]);
		const fetchFn = vi.fn();
		const result = await load({ fetch: fetchFn } as unknown as Parameters<typeof load>[0]);
		expect(result).toEqual({ tokens: [token] });
		expect(client.get).toHaveBeenCalledWith('/api/tokens', { fetch: fetchFn });
	});
});

describe('access keys', () => {
	it('creates a key in a dialog and shows it once', async () => {
		client.post.mockResolvedValue({ ...token, id: 4, name: 'Backup', token: 'dpat_synthetic' });
		url.current = '?add';
		show();
		screen.getByText('Read-only. Never expires. Never used');
		await fireEvent.input(screen.getByLabelText(/^Name/), { target: { value: ' Backup ' } });
		await fireEvent.click(screen.getByRole('radio', { name: 'Read-only' }));
		await fireEvent.input(screen.getByLabelText('Expires (optional)'), {
			target: { value: '2099-01-01' }
		});
		await fireEvent.submit(screen.getByLabelText(/^Name/).closest('form')!);
		await screen.findByDisplayValue('dpat_synthetic');
		expect(client.post).toHaveBeenCalledExactlyOnceWith(
			'/api/tokens',
			{ name: 'Backup', scope: 'read', expires_at: '2099-01-01' },
			{ fetch: undefined }
		);
		expect(invalidateAll).toHaveBeenCalledOnce();
		await fireEvent.click(button('Done'));
		expect(screen.queryByDisplayValue('dpat_synthetic')).toBeNull();
	});

	it('gives full access unless the reader narrows it, and says why a key was refused', async () => {
		client.post.mockRejectedValue(new Error('Token limit reached'));
		url.current = '?add';
		show([]);
		screen.getByText('No access keys yet');
		await fireEvent.input(screen.getByLabelText(/^Name/), { target: { value: 'Backup' } });
		await fireEvent.submit(screen.getByLabelText(/^Name/).closest('form')!);
		await screen.findAllByText('Token limit reached');
		expect(client.post.mock.calls[0][1]).toEqual({
			name: 'Backup',
			scope: 'full',
			expires_at: null
		});
		expect(screen.getByLabelText<HTMLInputElement>(/^Name/).value).toBe('Backup');
	});

	it('revokes a key only after a confirmation', async () => {
		client.del.mockRejectedValueOnce(new Error('Token not found')).mockResolvedValue(undefined);
		show();
		await fireEvent.click(button('Revoke Coach'));
		expect(client.del).not.toHaveBeenCalled();
		await fireEvent.click(button('Revoke key'));
		await screen.findAllByText('Token not found');
		await fireEvent.click(button('Revoke key'));
		await waitFor(() => expect(invalidateAll).toHaveBeenCalledOnce());
		expect(client.del).toHaveBeenLastCalledWith('/api/tokens/3', { fetch: undefined });
	});
});

describe('account data', () => {
	it('downloads the export as a file', () => {
		show();
		const link = screen.getByRole('link', { name: 'Download my data' });
		expect(link.getAttribute('href')).toBe('/api/account/export');
		expect(link.hasAttribute('download')).toBe(true);
		expect(link.hasAttribute('data-sveltekit-reload')).toBe(true);
	});

	it('deletes the account only after the exact phrase', async () => {
		const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 409 }));
		vi.stubGlobal('fetch', fetch);
		show();
		await fireEvent.click(button('Delete account'));
		const erase = button('Delete my account permanently');
		const phrase = screen.getByLabelText(/^Type DELETE test to confirm/);
		await fireEvent.input(phrase, { target: { value: 'DELETE other' } });
		expect(erase.disabled).toBe(true);
		await fireEvent.submit(phrase.closest('form')!);
		expect(fetch).not.toHaveBeenCalled();
		await fireEvent.input(phrase, { target: { value: 'DELETE test' } });
		await fireEvent.submit(phrase.closest('form')!);
		await screen.findAllByText(/Deletion failed/);
		expect(fetch).toHaveBeenCalledExactlyOnceWith('/api/account', {
			method: 'DELETE',
			headers: { 'content-type': 'application/json' },
			body: JSON.stringify({ id: 7, confirm: 'DELETE test' })
		});
	});
});

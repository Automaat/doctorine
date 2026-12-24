import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { stubDialogs } from '$lib/testDialogs';

const chooseLocale = vi.hoisted(() => vi.fn());
vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/settings') } }));
vi.mock('$lib/i18n', async (original) => ({
	...(await original<typeof import('$lib/i18n')>()),
	chooseLocale
}));
vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn().mockRejectedValue(new Error('offline')) }
}));

import Page from './+page.svelte';
import { load } from './+page';

beforeAll(stubDialogs);
afterEach(() => {
	cleanup();
	vi.clearAllMocks();
});

describe('general settings', () => {
	it('offers the language first and stores the choice for this device', async () => {
		document.documentElement.lang = 'pl';
		render(Page, { props: { data: { user: null } } });
		const headings = screen.getAllByRole('heading').map((title) => title.textContent);
		expect(headings.slice(0, 2)).toEqual(['Ustawienia', 'Język i wygląd']);
		screen.getByText('Tylko na tym urządzeniu');
		expect(screen.getByRole<HTMLInputElement>('radio', { name: 'Polski' }).checked).toBe(true);
		await fireEvent.click(screen.getByRole('radio', { name: 'English' }));
		expect(chooseLocale).toHaveBeenCalledExactlyOnceWith('en');
	});
});

describe('settings page load', () => {
	const visit = (search: string) =>
		load({ url: new URL(`http://frontend.test/settings${search}`) } as Parameters<typeof load>[0]);

	it.each(['connected', 'failed'])(
		'carries the Withings answer “%s” to its own page',
		(outcome) => {
			expect(() => visit(`?withings=${outcome}`)).toThrow(
				expect.objectContaining({
					status: 307,
					location: `/settings/connections/withings?withings=${outcome}`
				})
			);
		}
	);

	it('escapes an unexpected answer and otherwise stays here', () => {
		expect(() => visit('?withings=a%26b%23c')).toThrow(
			expect.objectContaining({ location: '/settings/connections/withings?withings=a%26b%23c' })
		);
		expect(visit('')).toBeUndefined();
	});
});

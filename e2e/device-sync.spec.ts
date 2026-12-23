import { expect, test } from '@playwright/test';

test('device settings compare scope revisions only after consent loads', async ({ page }) => {
	const client = {
		id: 42,
		account_id: 1,
		scopes: { calendar: 1, journal: 1 },
		created_at: '2026-01-01T00:00:00Z',
		expires_at: '2099-01-01T00:00:00Z',
		last_sync: null,
		revoked_at: null,
		cursor: 0
	};
	await page.route('**/api/sync/clients', (route) => route.fulfill({ json: [client] }));
	const pending = Promise.withResolvers<void>();
	await page.route(
		'**/api/consents',
		async (route) => {
			await pending.promise;
			await route.fulfill({ status: 503, json: {} });
		},
		{ times: 1 }
	);

	await page.goto('/settings');
	const approve = page.getByRole('button', { name: 'Approve client' });
	const refresh = page.getByRole('button', { name: 'Refresh', exact: true });
	const revoke = page.getByRole('button', { name: 'Revoke client 42' });
	const calendar = page.getByRole('listitem').filter({ hasText: 'Google Calendar totals' });
	const journal = page.getByRole('listitem').filter({ hasText: 'Structured journal entries' });
	const empty = page.getByText('No purposes enabled.');
	await expect(page.getByText('Checking consent…')).toBeVisible();
	await expect(calendar).toHaveText('Google Calendar totals · revision 1');
	await expect(journal).toHaveText('Structured journal entries · revision 1');
	await expect(approve).toBeDisabled();
	await expect(empty).toHaveCount(0);

	pending.resolve();
	await expect(page.getByText('Consent status unavailable.')).toBeVisible();
	await expect(calendar).toHaveText('Google Calendar totals · revision 1');
	await expect(journal).toHaveText('Structured journal entries · revision 1');
	await expect(page.getByText(/pair again/i)).toHaveCount(0);
	await expect(empty).toHaveCount(0);
	await expect(approve).toBeDisabled();
	await expect(revoke).toBeEnabled();

	await page.route(
		'**/api/consents',
		(route) =>
			route.fulfill({
				json: [
					{ source: 'device', purpose: 'calendar', granted: true, revision: 1 },
					{ source: 'doctorine', purpose: 'journal', granted: true, revision: 3 }
				]
			}),
		{ times: 1 }
	);
	await refresh.click();
	await expect(journal).toHaveText(
		'Structured journal entries · revision 1 · consent changed, pair again'
	);
	await expect(calendar).toHaveText('Google Calendar totals · revision 1');
	await page.getByRole('checkbox', { name: 'Google Calendar totals' }).check();
	await expect(approve).toBeEnabled();

	await page.route('**/api/consents', (route) => route.fulfill({ json: [] }), { times: 1 });
	await refresh.click();
	await expect(empty).toBeVisible();
	await expect(approve).toBeDisabled();
	await expect(revoke).toBeEnabled();
});

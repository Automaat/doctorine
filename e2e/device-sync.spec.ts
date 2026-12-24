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

	await page.goto('/settings/connections/devices?add');
	const dialog = page.getByRole('dialog', { name: 'Connect a device' });
	const create = dialog.getByRole('button', { name: 'Create key' });
	const cancel = dialog.getByRole('button', { name: 'Cancel' });
	const open = page.getByRole('button', { name: 'Connect a device' }).first();
	const refresh = page.getByRole('button', { name: 'Refresh the list' });
	const empty = dialog.getByText('No consent is turned on.');
	const stale = page.getByText(/pair again/i);
	const unavailable = dialog.getByText('Consent status unavailable.');
	await expect(dialog.getByText('Checking consent…')).toBeVisible();
	await expect(create).toBeDisabled();
	await expect(empty).toHaveCount(0);

	pending.resolve();
	await expect(unavailable).toBeVisible();
	await expect(empty).toHaveCount(0);
	await expect(create).toBeDisabled();
	await cancel.click();
	await expect(stale).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Disconnect Device no. 42' })).toBeEnabled();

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
	await expect(stale).toContainText('journal', { ignoreCase: true });
	await expect(stale).not.toContainText('Calendar');
	await open.click();
	await dialog.getByRole('checkbox', { name: /Calendar/ }).check();
	await expect(create).toBeEnabled();
	await cancel.click();

	await page.route('**/api/consents', (route) => route.fulfill({ json: [] }), { times: 1 });
	await refresh.click();
	await open.click();
	await expect(empty).toBeVisible();
	await expect(create).toBeDisabled();
});

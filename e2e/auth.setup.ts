import { expect, test } from '@playwright/test';
import { ADMIN_PASSWORD, ADMIN_USERNAME, STORAGE_STATE } from './credentials';

test('login', async ({ page }) => {
	await page.goto('/login');
	await expect(page.getByRole('button', { name: 'Zaloguj się' })).toBeVisible();
	await page.getByRole('radio', { name: 'English' }).check({ force: true });
	await page.getByLabel('Username').fill(ADMIN_USERNAME);
	await page.getByLabel('Password').fill(ADMIN_PASSWORD);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(page).toHaveURL('/');
	await expect(page.getByRole('heading', { name: 'Today' })).toBeVisible();
	await page.context().storageState({ path: STORAGE_STATE });
});

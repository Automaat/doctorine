import { test, expect } from '@playwright/test';
import { ADMIN_USERNAME, ADMIN_PASSWORD } from './credentials';

test.use({ storageState: { cookies: [], origins: [] }, viewport: { width: 375, height: 812 } });
test('an evening reminder returns to the selected day after login', async ({ page }) => {
	const day = '/journal/evening/2026-01-03';
	await page.goto(day);
	await expect(page).toHaveURL('/login');
	await page.getByLabel('Nazwa użytkownika').fill(ADMIN_USERNAME);
	await page.getByLabel('Hasło', { exact: true }).fill(ADMIN_PASSWORD);
	await page.getByRole('button', { name: 'Zaloguj się', exact: true }).click();
	await expect(page).toHaveURL(day);
	await expect(page.getByRole('heading', { name: 'Podsumuj dzień' })).toBeVisible();
	await page.goto('/');
	await expect(page).toHaveURL('/');
});

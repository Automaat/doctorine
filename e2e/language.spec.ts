import { expect, test } from '@playwright/test';

test('Polish is the default and English is a choice kept on the device', async ({ page }) => {
	await page.context().clearCookies({ name: 'doctorine_lang' });
	await page.goto('/');
	const html = page.locator('html');
	const heading = page.getByRole('main').getByRole('heading', { level: 1 });
	await expect(html).toHaveAttribute('lang', 'pl');
	await expect(heading).toHaveText('Dziś');
	await expect(page.getByRole('link', { name: 'Przejdź do treści' })).toBeAttached();
	await expect(page.getByRole('button', { name: 'Wyloguj' })).toBeVisible();

	await page.goto('/settings');
	await expect(heading).toHaveText('Ustawienia');
	await page.getByRole('radio', { name: 'English' }).check({ force: true });
	await expect(heading).toHaveText('Settings');
	await expect(html).toHaveAttribute('lang', 'en');
	await page.goto('/results');
	await expect(heading).toHaveText('Lab results');
	await expect(page.getByRole('button', { name: 'Log out' })).toBeVisible();

	await page.goto('/settings');
	await page.getByRole('radio', { name: 'Polski' }).check({ force: true });
	await expect(heading).toHaveText('Ustawienia');
});

test('each reader gets their own language from the server', async ({ browser, baseURL }) => {
	const titles = await Promise.all(
		['pl', 'en'].map(async (lang) => {
			const context = await browser.newContext({
				baseURL,
				javaScriptEnabled: false,
				storageState: { cookies: [], origins: [] }
			});
			await context.addCookies([{ name: 'doctorine_lang', value: lang, url: baseURL! }]);
			const page = await context.newPage();
			await page.goto('/login');
			const text = await page.getByRole('main').textContent();
			await context.close();
			return text;
		})
	);
	expect(titles[0]).toContain('Hasło');
	expect(titles[1]).toContain('Password');
});

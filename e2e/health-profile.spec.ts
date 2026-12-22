import { expect, test } from '@playwright/test';

test('mobile profile keeps exclusions across reload and clears them on confirmation', async ({
	page
}) => {
	await page.setViewportSize({ width: 360, height: 800 });
	await page.goto('/settings');
	const alcohol = page.getByRole('combobox', { name: 'Alcohol' });
	const caffeine = page.getByRole('button', { name: 'Caffeine' });
	await expect(alcohol).toHaveValue('');
	await alcohol.selectOption('abstinent');
	await caffeine.click();
	await page.getByRole('button', { name: 'Save profile' }).click();
	await expect(page.getByText('Profile saved.')).toBeVisible();
	await page.reload();
	await expect(alcohol).toHaveValue('abstinent');
	await expect(caffeine).toHaveAttribute('aria-pressed', 'true');
	const profile = page.locator('section').filter({ has: alcohol }).last();
	expect(await profile.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	page.once('dialog', (dialog) => dialog.accept());
	await page.getByRole('button', { name: 'Clear profile' }).click();
	await expect(page.getByText('Profile cleared.')).toBeVisible();
	await page.reload();
	await expect(alcohol).toHaveValue('');
	await expect(caffeine).toHaveAttribute('aria-pressed', 'false');
});

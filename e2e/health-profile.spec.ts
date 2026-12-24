import { expect, test } from '@playwright/test';

test('mobile profile keeps exclusions across reload and clears them on confirmation', async ({
	page
}) => {
	await page.setViewportSize({ width: 360, height: 800 });
	await page.goto('/settings');
	const notices = page.getByRole('region', { name: 'Notifications' });
	const alcohol = page.getByRole('combobox', { name: 'Alcohol' });
	const caffeine = page.getByRole('checkbox', { name: 'Caffeine' });
	await expect(alcohol).toHaveValue('');
	await alcohol.selectOption('abstinent');
	await caffeine.check();
	await page.getByRole('button', { name: 'Save profile' }).click();
	await expect(notices.getByText('Profile saved')).toBeVisible();
	await page.reload();
	await expect(alcohol).toHaveValue('abstinent');
	await expect(caffeine).toBeChecked();
	const profile = page.locator('section').filter({ has: alcohol }).last();
	expect(await profile.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	await page.getByRole('button', { name: 'Clear profile' }).click();
	await page.getByRole('button', { name: 'Clear answers' }).click();
	await expect(notices.getByText('Profile cleared')).toBeVisible();
	await page.reload();
	await expect(alcohol).toHaveValue('');
	await expect(caffeine).not.toBeChecked();
});

import { expect, test } from '@playwright/test';

test('saving an examination clears the title and restores the default category', async ({
	page
}) => {
	await page.goto('/examinations');
	await page.route('**/api/examinations', (route) =>
		route.request().method() === 'POST'
			? route.fulfill({ status: 201, json: {} })
			: route.continue()
	);
	const title = page.getByLabel('Title', { exact: true });
	const category = page.getByLabel('Category');
	await title.fill('Synthetic exam');
	await page.getByLabel('Exam date').fill('2026-03-10');
	await category.fill('Other');
	await page.getByRole('button', { name: 'Add examination' }).click();
	await expect(title).toHaveValue('');
	await expect(category).toHaveValue('general');
});

test('uploading a document restores the default document type', async ({ page }) => {
	await page.goto('/documents');
	await page.route('**/api/documents', (route) =>
		route.request().method() === 'POST'
			? route.fulfill({ status: 201, json: {} })
			: route.continue()
	);
	const type = page.getByLabel('Document type');
	await page.getByLabel('File', { exact: true }).setInputFiles({
		name: 'synthetic.txt',
		mimeType: 'text/plain',
		buffer: Buffer.from('Synthetic document')
	});
	await type.fill('Other');
	await page.getByRole('button', { name: 'Upload', exact: true }).click();
	await expect(type).toHaveValue('medical');
});

test('an empty exam focuses the title before the date', async ({ page }) => {
	await page.goto('/examinations');
	await page.getByRole('button', { name: 'Add examination' }).click();
	await expect(page.getByLabel('Title', { exact: true })).toBeFocused();
});

test('a new treatment focuses its name before the date or instructions', async ({ page }) => {
	await page.goto('/treatments');
	await page.getByRole('button', { name: 'Add event' }).click();
	const submit = page.getByRole('button', { name: 'Save event' });
	const name = page.getByLabel('Treatment name');
	await submit.click();
	await expect(name).toBeFocused();
	await page.getByLabel('Date unknown', { exact: true }).check();
	await submit.click();
	await expect(name).toBeFocused();
});

test('an incomplete supplement focuses its name before the ingredient', async ({ page }) => {
	await page.goto('/supplements');
	await page.getByRole('button', { name: 'Add supplement' }).click();
	await page.getByRole('button', { name: 'Add ingredient' }).click();
	await page.locator('form').getByRole('button', { name: 'Add supplement' }).click();
	await expect(page.getByLabel('Name', { exact: true })).toBeFocused();
});

test('an invalid token form focuses the name before a past expiry', async ({ page }) => {
	await page.goto('/settings');
	await page.getByLabel('Expires (optional)').fill('2000-01-01');
	await page.getByRole('button', { name: 'Create token' }).click();
	await expect(page.getByLabel('Name', { exact: true })).toBeFocused();
});

test('an illness with an incomplete date focuses the title first', async ({ page }) => {
	await page.goto('/illnesses');
	const date = page.getByLabel('Diagnosed on');
	await date.focus();
	await date.press('ArrowUp');
	expect(await date.evaluate((input: HTMLInputElement) => input.validity.badInput)).toBe(true);
	await page.getByRole('button', { name: 'Add illness' }).click();
	await expect(page.getByLabel('Title', { exact: true })).toBeFocused();
});

test('reminder enrollment focuses the chat ID before an incomplete snooze date', async ({
	page
}) => {
	await page.route('**/api/reminders', (route) =>
		route.fulfill({
			json: {
				available: true,
				enabled: false,
				registered: false,
				timezone: 'Europe/Warsaw',
				mute_dates: false,
				mute_recap: false,
				snooze_until: ''
			}
		})
	);
	await page.goto('/settings');
	const date = page.getByLabel('Snooze until (optional)');
	await date.focus();
	await date.press('ArrowUp');
	expect(await date.evaluate((input: HTMLInputElement) => input.validity.badInput)).toBe(true);
	await page.getByRole('button', { name: 'Verify and enable reminders' }).click();
	await expect(page.getByLabel(/private chat ID/)).toBeFocused();
});

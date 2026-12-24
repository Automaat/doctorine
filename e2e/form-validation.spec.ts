import { expect, test } from '@playwright/test';

test('a saved examination closes the form and the next one starts clean', async ({ page }) => {
	await page.goto('/examinations?add');
	await page.route('**/api/examinations', (route) =>
		route.request().method() === 'POST'
			? route.fulfill({ status: 201, json: {} })
			: route.continue()
	);
	const dialog = page.getByRole('dialog', { name: 'Add an exam' });
	await dialog.getByLabel('Title', { exact: true }).fill('Synthetic exam');
	await dialog.getByLabel('Exam date').fill('2026-03-10');
	await dialog.getByText('More details', { exact: true }).click();
	await dialog.getByLabel('Category').fill('');
	const saved = page.waitForRequest(
		(request) => request.method() === 'POST' && request.url().endsWith('/api/examinations')
	);
	await dialog.getByRole('button', { name: 'Save exam' }).click();
	expect((await saved).postDataJSON()).toMatchObject({
		title: 'Synthetic exam',
		category: 'general'
	});
	await expect(dialog).toBeHidden();
	await page.getByRole('button', { name: 'Add by hand' }).first().click();
	await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue('');
});

test('a document without a type is sent as medical', async ({ page }) => {
	await page.goto('/documents?add');
	await page.route('**/api/documents', (route) =>
		route.request().method() === 'POST'
			? route.fulfill({ status: 201, json: {} })
			: route.continue()
	);
	const dialog = page.getByRole('dialog', { name: 'Add document' });
	await dialog.getByLabel('File', { exact: true }).setInputFiles({
		name: 'synthetic.pdf',
		mimeType: 'application/pdf',
		buffer: Buffer.from('%PDF-1.4 synthetic')
	});
	const saved = page.waitForRequest(
		(request) => request.method() === 'POST' && request.url().endsWith('/api/documents')
	);
	await dialog.getByRole('button', { name: 'Upload', exact: true }).click();
	expect((await saved).postData()).toMatch(/name="document_type"\s+medical/);
	await expect(dialog).toBeHidden();
});

test('unsaved words are kept until the reader agrees to drop them', async ({ page }) => {
	await page.goto('/weights?add');
	const dialog = page.getByRole('dialog', { name: 'Add weight' });
	const note = dialog.getByLabel('Note (optional)');
	await note.fill('Synthetic note');
	page.once('dialog', (question) => question.dismiss());
	await page.keyboard.press('Escape');
	await expect(note).toHaveValue('Synthetic note');
	page.once('dialog', (question) => question.accept());
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toBeHidden();
});

test('a refused save keeps the form open with the reason', async ({ page }) => {
	await page.route('**/api/weights', (route) =>
		route.request().method() === 'POST'
			? route.fulfill({ status: 422, json: { detail: 'Weight must be greater than 0' } })
			: route.continue()
	);
	await page.goto('/weights?add');
	const dialog = page.getByRole('dialog', { name: 'Add weight' });
	await dialog.getByLabel(/Weight \(kg\)/).fill('78,5');
	const sent = page.waitForRequest((request) => request.method() === 'POST');
	await dialog.getByRole('button', { name: 'Save measurement' }).click();
	expect((await sent).postDataJSON()).toMatchObject({ weight_kg: 78.5 });
	await expect(dialog.getByRole('alert').first()).toContainText('Weight must be greater than 0');
	await expect(dialog.getByLabel(/Weight \(kg\)/)).toHaveValue('78,5');
});

test('an empty exam focuses the title before the date', async ({ page }) => {
	await page.goto('/examinations?add');
	await page.getByRole('button', { name: 'Save exam' }).click();
	await expect(page.getByLabel('Title', { exact: true })).toBeFocused();
});

test('a new treatment focuses its name before the date or instructions', async ({ page }) => {
	await page.goto('/treatments?add');
	const submit = page.getByRole('button', { name: 'Save event' });
	const name = page.getByLabel('Treatment name');
	await submit.click();
	await expect(name).toBeFocused();
	await page.getByLabel('Date unknown', { exact: true }).check();
	await submit.click();
	await expect(name).toBeFocused();
});

test('an incomplete supplement focuses its name before the ingredient', async ({ page }) => {
	await page.goto('/supplements?add');
	const dialog = page.getByRole('dialog', { name: 'New supplement' });
	await dialog.getByText('More options', { exact: true }).click();
	await dialog.getByRole('button', { name: 'Add ingredient' }).click();
	await dialog.getByRole('button', { name: 'Add supplement' }).click();
	await expect(dialog.getByLabel('Name', { exact: true })).toBeFocused();
});

test('an invalid key form focuses the name before a past expiry', async ({ page }) => {
	await page.goto('/settings/account?add');
	const dialog = page.getByRole('dialog', { name: 'New access key' });
	await dialog.getByLabel('Expires (optional)').fill('2000-01-01');
	await dialog.getByRole('button', { name: 'Create key' }).click();
	await expect(dialog.getByLabel('Name', { exact: true })).toBeFocused();
});

test('a condition with an incomplete date focuses the title first', async ({ page }) => {
	await page.goto('/illnesses?add');
	const date = page.getByLabel('Diagnosed on');
	await date.focus();
	await date.press('ArrowUp');
	expect(await date.evaluate((input: HTMLInputElement) => input.validity.badInput)).toBe(true);
	await page.getByRole('button', { name: 'Save condition' }).click();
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
	await page.getByRole('button', { name: 'Turn on reminders' }).click();
	const date = page.getByLabel('Snooze until (optional)');
	await date.focus();
	await date.press('ArrowUp');
	expect(await date.evaluate((input: HTMLInputElement) => input.validity.badInput)).toBe(true);
	await page.getByRole('button', { name: 'Verify and enable reminders' }).click();
	await expect(page.getByLabel(/private chat ID/)).toBeFocused();
});

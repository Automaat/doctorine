import { expect, test, type Locator, type Page } from '@playwright/test';

const pages = [
	['/', 'Dashboard'],
	['/weekly', 'Weekly review'],
	['/measurements', 'Measurement history'],
	['/history', 'Ask about your history'],
	['/documents', 'Documents'],
	['/examinations', 'Examinations'],
	['/visit', 'Visit summary'],
	['/illnesses', 'Illnesses'],
	['/supplements', 'Supplements'],
	['/treatments', 'Treatment history'],
	['/weights', 'Weight'],
	['/blood-pressure', 'Blood pressure'],
	['/experiments', 'Habit experiments'],
	['/settings', 'Settings']
];

test('phone drawer returns focus and closes after navigation', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/');
	const menu = page.getByRole('button', { name: 'Menu', exact: true });
	await menu.click();
	const drawer = page.getByRole('dialog');
	await expect(drawer.getByRole('link', { name: 'Dashboard' })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await page.keyboard.press('Escape');
	await expect(menu).toBeFocused();
	await menu.click();
	await drawer.getByRole('link', { name: 'Treatments' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Treatment history');
	await expect(drawer).toBeHidden();
	await menu.click();
	await expect(drawer.getByRole('link', { name: 'Treatments' })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await expect(drawer.getByRole('button', { name: 'Logout' })).toBeVisible();
});

test('keyboard users can skip the navigation and fold the sidebar', async ({ page }) => {
	await page.goto('/');
	const skip = page.getByRole('link', { name: 'Skip to content' });
	await skip.focus();
	await page.keyboard.press('Enter');
	await expect(page.getByRole('main')).toBeFocused();
	await page.getByRole('button', { name: 'Collapse' }).click();
	await expect(page.getByRole('button', { name: 'Logout' })).toBeVisible();
	await page.getByRole('link', { name: 'Exams', exact: true }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Examinations');
	await expect(page.getByRole('link', { name: 'Exams', exact: true })).toHaveAttribute(
		'aria-current',
		'page'
	);
});

async function checkWords(labels: Locator, width: number) {
	const split = await labels.evaluateAll((elements) => {
		const broken: string[] = [];
		const range = document.createRange();
		for (const element of elements) {
			const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
			while (walker.nextNode()) {
				const node = walker.currentNode;
				for (const word of (node.textContent ?? '').matchAll(/[a-z]+/gi)) {
					range.setStart(node, word.index);
					range.setEnd(node, word.index + word[0].length);
					if (range.getClientRects().length > 1) broken.push(word[0]);
				}
			}
		}
		return broken;
	});
	expect.soft(split, `Split labels at ${width}px`).toEqual([]);
}

async function checkLayout(page: Page, width: number, colorScheme: 'light' | 'dark') {
	await page.setViewportSize({ width, height: 812 });
	await page.emulateMedia({ colorScheme });
	await expect(page.locator('html')).toHaveCSS('color-scheme', colorScheme);
	await page.evaluate(() => document.fonts.ready);
	const overflow = await page
		.getByRole('main')
		.evaluate((main) =>
			Math.max(
				main.scrollWidth - main.clientWidth,
				document.documentElement.scrollWidth - document.documentElement.clientWidth
			)
		);
	expect.soft(overflow, `${width}px, ${colorScheme}`).toBeLessThanOrEqual(1);
	await checkWords(page.locator('.data-table th:visible'), width);
}

for (const [path, title] of pages) {
	test(`${title} fits phone, tablet and desktop layouts`, async ({ page }) => {
		await page.goto(path);
		await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toHaveText(title);
		await checkLayout(page, 320, 'light');
		await checkLayout(page, 768, 'dark');
		await checkLayout(page, 1024, 'light');
		await checkLayout(page, 1440, 'light');
	});
}

async function checkTableLabels(page: Page) {
	const table = page.locator('.table-cards');
	async function checkWidth(width: number) {
		await checkLayout(page, width, 'light');
		await checkWords(table.locator('td'), width);
		const overflow = await table.evaluate((el) => el.scrollWidth - el.clientWidth);
		expect.soft(overflow, `Table overflow at ${width}px`).toBeLessThanOrEqual(1);
	}
	await checkWidth(550);
	await checkWidth(600);
	await checkWidth(610);
	await checkWidth(640);
	await checkWidth(800);
	await checkWidth(860);
	await checkWidth(900);
}

test('illness status stays readable with and without the sidebar', async ({ page }) => {
	await page.goto('/illnesses');
	await page.getByLabel('Title').fill('Synthetic thyroid monitoring');
	await page.getByLabel('Status').selectOption('monitoring');
	await page.getByLabel('Diagnosed on').fill('2026-03-10');
	await page.getByLabel('Clinician').fill('Demo Endocrinology');
	await page.getByLabel('Notes').fill('Synthetic record for testing reminders.');
	await page.getByRole('button', { name: 'Add illness' }).click();
	await expect(page.locator('td[data-label="Status"]').first()).toHaveText('monitoring');
	await checkTableLabels(page);
});

test('reading actions stay readable with and without the sidebar', async ({ page }) => {
	await page.goto('/blood-pressure');
	await page.getByLabel(/Systolic/).fill('120.5');
	await page.getByLabel(/Diastolic/).fill('80');
	await page.getByRole('button', { name: 'Add reading' }).click();
	await expect(page.getByText('Reading saved.')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Delete' }).first()).toBeVisible();
	await checkTableLabels(page);
});

test('supplement preview keeps the date label and day names readable', async ({ page }) => {
	await page.goto('/supplements');
	await page.getByRole('button', { name: 'Add supplement' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Synthetic ' + crypto.randomUUID());
	await page.getByLabel('Daily servings').fill('1');
	await page.locator('form').getByRole('button', { name: 'Add supplement' }).click();
	const from = page.getByText('From', { exact: true });
	await expect(from).toBeVisible();
	const days = page.getByRole('button', { name: /Today|Tomorrow/ });
	await expect(days).toHaveCount(2);
	async function checkPreview(width: number) {
		await checkLayout(page, width, 'light');
		await checkWords(from.or(days), width);
	}
	await checkPreview(320);
	await checkPreview(375);
	await checkPreview(768);
	await checkPreview(1024);
	await checkPreview(2560);
});

test('a structured exam keeps its result and the parent navigation on the details page', async ({
	page
}) => {
	const title = 'Synthetic exam ' + crypto.randomUUID();
	await page.goto('/examinations');
	await page.getByLabel('Title', { exact: true }).fill(title);
	await page.getByLabel('Exam date').fill('2026-03-10');
	await page.getByRole('button', { name: 'Add result' }).click();
	await page.getByRole('combobox', { name: 'Result', exact: true }).fill('Synthetic marker');
	await page.getByLabel('Value', { exact: true }).fill('<5,0');
	await page.getByRole('button', { name: 'Add examination' }).click();
	await page.getByRole('link', { name: title }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText(title);
	await expect(page.getByRole('link', { name: 'Exams', exact: true })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await expect(page.getByText('Synthetic marker', { exact: true })).toBeVisible();
	await expect(page.getByText('<5,0', { exact: true })).toBeVisible();
	await checkLayout(page, 320, 'dark');
	await page.getByRole('link', { name: 'Back' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Examinations');
});

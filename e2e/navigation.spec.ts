import { expect, test, type Locator, type Page } from '@playwright/test';

const pages = [
	['/', 'Today'],
	['/weekly', 'Weekly review'],
	['/journal', 'Journal'],
	['/journal/timeline', 'Travel and days'],
	['/journal/comparisons', 'Comparisons'],
	['/journal/assistant', 'Assistant'],
	['/results', 'Lab results'],
	['/examinations', 'Exams'],
	['/documents', 'Documents'],
	['/history', 'Ask about your history'],
	['/measurements', 'Measurements'],
	['/weights', 'Weight'],
	['/blood-pressure', 'Blood pressure'],
	['/supplements', 'Supplements'],
	['/treatments', 'Treatment history'],
	['/illnesses', 'Conditions'],
	['/visit', 'Doctor visit'],
	['/experiments', 'Habit experiments'],
	['/settings', 'Settings'],
	['/settings/privacy', 'Consents'],
	['/settings/connections', 'Connections'],
	['/settings/account', 'Account and access']
];

test('phone bar opens the drawer, returns focus and follows navigation', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/');
	const bar = page.getByRole('navigation', { name: 'Main places' });
	await expect(bar.getByRole('link', { name: 'Today' })).toHaveAttribute('aria-current', 'page');
	await bar.getByRole('link', { name: 'Results' }).click();
	await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toHaveText('Lab results');
	await expect(bar.getByRole('link', { name: 'Results' })).toHaveAttribute('aria-current', 'page');

	const more = bar.getByRole('button', { name: 'More' });
	await more.click();
	const drawer = page.getByRole('dialog', { name: 'Navigation' });
	await expect(drawer.getByRole('link', { name: 'Results' })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await page.keyboard.press('Escape');
	await expect(more).toBeFocused();
	await more.click();
	await drawer.getByRole('link', { name: 'Medicines' }).click();
	await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toHaveText('Supplements');
	await expect(drawer).toBeHidden();
	await page.getByRole('main').getByRole('link', { name: 'Treatment history' }).click();
	await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toHaveText(
		'Treatment history'
	);
	await more.click();
	await expect(drawer.getByRole('link', { name: 'Medicines' })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await expect(drawer.getByRole('button', { name: 'Log out' })).toBeVisible();
});

test('keyboard users can skip the navigation and fold the sidebar', async ({ page }) => {
	await page.goto('/');
	const skip = page.getByRole('link', { name: 'Skip to content' });
	await skip.focus();
	await page.keyboard.press('Enter');
	await expect(page.getByRole('main')).toBeFocused();
	await page.getByRole('button', { name: 'Collapse' }).click();
	await expect(page.getByRole('button', { name: 'Log out' })).toBeVisible();
	const results = page.getByRole('link', { name: 'Results', exact: true });
	await results.click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Lab results');
	await expect(results).toHaveAttribute('aria-current', 'page');
});

async function checkWords(labels: Locator, width: number) {
	const split = await labels.evaluateAll((elements) => {
		const broken: string[] = [];
		const range = document.createRange();
		for (const element of elements) {
			const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
			while (walker.nextNode()) {
				const node = walker.currentNode;
				for (const word of (node.textContent ?? '').matchAll(/\p{L}+/gu)) {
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
	await checkWords(page.getByRole('main').locator('th:visible, button:visible'), width);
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

async function tabTo(target: Locator) {
	const page = target.page();
	await expect(target).toBeVisible();
	await expect(async () => {
		await page.keyboard.press('Tab');
		expect(await target.evaluate((el) => el === document.activeElement)).toBe(true);
	}).toPass({ intervals: [20], timeout: 5000 });
	await expect(target).toBeFocused();
	await expect(target).toBeInViewport({ ratio: 1 });
}

async function checkConsent(control: Locator, width: number) {
	const row = control.page().getByRole('listitem').filter({ has: control });
	const copy = row.locator('label[for], p');
	await expect(copy).toHaveCount(2);
	await checkWords(copy, width);
	const switchBox = await control.boundingBox();
	const rowBox = await row.boundingBox();
	if (!switchBox || !rowBox) throw new Error(`Missing switch or row at ${width}px`);
	const fits = await copy.evaluateAll(
		(elements, { track, bounds }) =>
			elements.every((el) => {
				const box = el.getBoundingClientRect();
				const gap = box.right < track.x || box.bottom < track.y;
				const contained = box.top >= bounds.y && box.bottom <= bounds.y + bounds.height;
				const clipped =
					getComputedStyle(el).overflowY !== 'visible' && el.scrollHeight > el.clientHeight;
				return (
					box.width > 0 &&
					box.height > 0 &&
					gap &&
					contained &&
					!clipped &&
					el.scrollWidth <= el.clientWidth
				);
			}),
		{ track: switchBox, bounds: rowBox }
	);
	expect(fits, `Text fits inside the row clear of the switch at ${width}px`).toBe(true);
}

for (const language of ['pl', 'en']) {
	test(`Garmin consents from Journal (${language})`, async ({ page, baseURL }) => {
		const pl = language === 'pl';
		const off = (source: string, purpose: string) => ({
			source,
			purpose,
			granted: false,
			revision: 0
		});
		const saved = [off('garmin-personal', 'context'), off('garmin-personal', 'extended')];
		await page.context().addCookies([{ name: 'doctorine_lang', value: language, url: baseURL! }]);
		await page.route('**/api/journal?*', (route) => route.fulfill({ json: [] }));
		await page.route('**/api/consents', (route) => {
			if (route.request().method() === 'POST') {
				const change = route.request().postDataJSON();
				const row = saved.find((item) => item.purpose === change.purpose);
				if (!row || row.source !== change.source) return route.fulfill({ status: 400 });
				row.granted = change.granted;
				row.revision = change.revision;
				return route.fulfill({ status: 204 });
			}
			return route.fulfill({
				// Preceding rows put the switches near the fixed bar on short phones.
				json: [
					off('doctorine', 'journal'),
					off('doctorine', 'sensitive'),
					off('telegram', 'journal'),
					...saved,
					off('home-assistant', 'presence'),
					off('home-assistant', 'light')
				]
			});
		});

		await page.setViewportSize({ width: 375, height: 667 });
		await page.goto('/journal');
		const link = page.getByRole('link', {
			name: pl ? 'Inne źródła i zgody' : 'Other sources and consents'
		});
		await tabTo(link);
		await checkWords(link, 375);
		expect(await link.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
		await page.keyboard.press('Enter');
		await expect(page).toHaveURL('/settings/privacy');
		const clock = page.getByRole('switch', {
			name: pl ? 'Godziny snu i rodzaj treningu' : 'Sleep times and workout type',
			exact: true
		});
		const extended = page.getByRole('switch', {
			name: pl ? 'Stres, regeneracja i trening' : 'Stress, recovery and training',
			exact: true
		});
		await expect(clock).toHaveAccessibleDescription(pl ? /czas lokalny/ : /local time/);
		await expect(extended).toHaveAccessibleDescription(/Body Battery/);
		const bar = page.getByRole('navigation', { name: pl ? 'Główne miejsca' : 'Main places' });
		async function toggle(control: Locator, checked: boolean) {
			await tabTo(control);
			const box = await control.boundingBox();
			const nav = await bar.boundingBox();
			if (!box || !nav) throw new Error('Missing focus target or phone navigation');
			expect(box.y + box.height).toBeLessThan(nav.y);
			await page.keyboard.press('Space');
			await expect(control).not.toHaveAttribute('aria-busy', 'true');
			await expect(control).toBeChecked({ checked });
		}

		await toggle(clock, true);
		await expect(extended).not.toBeChecked();
		expect(saved.map((row) => row.granted)).toEqual([true, false]);
		await toggle(extended, true);
		await expect(clock).toBeChecked();
		expect(saved.map((row) => row.granted)).toEqual([true, true]);

		await page.setViewportSize({ width: 390, height: 740 });
		await page.reload();
		await toggle(clock, false);
		await expect(extended).toBeChecked();
		expect(saved.map((row) => row.granted)).toEqual([false, true]);
		await toggle(extended, false);
		await expect(clock).not.toBeChecked();
		expect(saved.map((row) => row.granted)).toEqual([false, false]);

		async function layout(width: number) {
			await checkLayout(page, width, 'light');
			await checkConsent(clock, width);
			await checkConsent(extended, width);
		}
		await layout(2560);
		await layout(1024);
		await layout(768);
		await layout(390);
		await layout(320);
	});
}

test('a condition is saved from the dialog and listed with its status', async ({ page }) => {
	const title = 'Synthetic thyroid ' + crypto.randomUUID();
	await page.goto('/illnesses?add');
	const dialog = page.getByRole('dialog', { name: 'Add condition' });
	await dialog.getByLabel('Title').fill(title);
	await dialog.getByRole('radio', { name: 'Monitored' }).check({ force: true });
	await dialog.getByRole('button', { name: 'Save condition' }).click();
	await expect(dialog).toBeHidden();
	const row = page.getByRole('main').getByRole('listitem').filter({ hasText: title });
	await expect(row).toContainText('Monitored');
	await checkLayout(page, 320, 'light');
	await checkLayout(page, 900, 'light');
});

test('a blood pressure reading is saved from the dialog and stays readable', async ({ page }) => {
	await page.goto('/blood-pressure');
	await page.getByRole('button', { name: 'Add reading' }).first().click();
	const dialog = page.getByRole('dialog', { name: 'Add blood pressure' });
	await dialog.getByLabel(/Systolic/).fill('120.5');
	await dialog.getByLabel(/Diastolic/).fill('80');
	await dialog.getByRole('button', { name: 'Save reading' }).click();
	await expect(dialog).toBeHidden();
	await expect(page.getByRole('main')).toContainText('120.5/80');
	await expect(
		page.getByRole('button', { name: /^Options for the reading/ }).first()
	).toBeVisible();
	await checkLayout(page, 320, 'light');
	await checkLayout(page, 900, 'dark');
});

test('supplement preview keeps the date label and day names readable', async ({ page }) => {
	await page.goto('/supplements');
	await page.getByRole('button', { name: 'Add supplement' }).first().click();
	const dialog = page.getByRole('dialog', { name: 'New supplement' });
	await dialog.getByLabel('Name', { exact: true }).fill('Synthetic ' + crypto.randomUUID());
	await dialog.getByLabel('Servings a day').fill('1');
	await dialog.getByRole('button', { name: 'Add supplement' }).click();
	await expect(dialog).toBeHidden();
	await page.getByRole('button', { name: 'Coming days' }).click();
	const from = page.getByText('Start from', { exact: true });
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
	await page.goto('/examinations?add');
	const dialog = page.getByRole('dialog', { name: 'Add an exam' });
	await dialog.getByLabel('Title', { exact: true }).fill(title);
	await dialog.getByLabel('Exam date').fill('2026-03-10');
	await dialog.getByRole('combobox').first().fill('Synthetic marker');
	await dialog
		.getByLabel(/^Value/)
		.first()
		.fill('<5,0');
	await dialog.getByRole('button', { name: 'Save exam' }).click();
	await expect(dialog).toBeHidden();
	await page.getByRole('link', { name: title }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText(title);
	await expect(page.getByRole('link', { name: 'Exams', exact: true })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await expect(page.getByText('Synthetic marker', { exact: true })).toBeVisible();
	await expect(page.getByText('<5,0', { exact: true })).toBeVisible();
	await checkLayout(page, 320, 'dark');
	await page.getByRole('link', { name: 'All exams' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Exams');
});

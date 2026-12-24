import { expect, test, type Page, type Route } from '@playwright/test';

const scale = {
	day: '2024-02-29',
	metric: 'weight',
	definition: 'body_mass',
	unit: 'kg',
	value: 72.5,
	observed_at: '2024-02-28T23:15:00Z',
	timezone: 'Europe/Warsaw',
	source_id: 'garmin-personal',
	profile: 'synthetic',
	priority: 10,
	quality: 'reported',
	sample_id: 'scale',
	group_id: 'a',
	revision: 1
};
const manual = {
	...scale,
	sample_id: 'note',
	value: 70,
	source_id: 'manual',
	priority: 0,
	group_id: undefined,
	profile: '',
	quality: 'manual',
	observed_at: null,
	timezone: undefined
};
const fat = {
	...scale,
	sample_id: 'fat',
	metric: 'body_fat',
	definition: 'mass_fraction',
	unit: 'percent',
	value: 20
};
const mass = {
	...scale,
	sample_id: 'mass',
	metric: 'fat_mass',
	definition: 'from_weight_and_body_fat',
	quality: 'derived',
	value: 14.5
};

const picker = (page: Page) => page.getByRole('button', { name: /^Choose a month, now/ });
const monthField = (page: Page) => page.getByLabel('Month', { exact: true });

async function openPicker(page: Page) {
	await picker(page).press('Enter');
	await expect(picker(page)).toHaveAttribute('aria-expanded', 'true');
	await expect(monthField(page)).toBeVisible();
}

async function asText(page: Page) {
	await monthField(page).evaluate((input: HTMLInputElement) => (input.type = 'text'));
}

async function openDetails(page: Page) {
	await page.locator('summary', { hasText: 'Sources and details' }).press('Enter');
}

test('browse scale and watch history by keyboard on a narrow screen', async ({ page }) => {
	await page.setViewportSize({ width: 320, height: 800 });
	const requests: URL[] = [];
	await page.route('**/api/**', (route) => {
		const url = new URL(route.request().url());
		requests.push(url);
		if (url.pathname === '/api/measurements/daily') {
			const steps = {
				...scale,
				metric: 'steps',
				definition: 'daily_total',
				unit: 'count',
				value: 0
			};
			return route.fulfill({ json: url.searchParams.get('from') === '2024-02-01' ? [steps] : [] });
		}
		return route.fulfill({ json: [manual, scale, fat, mass] });
	});
	await page.goto('/measurements?month=2024-02&metric=weight&owner=123');
	const main = page.getByRole('main');
	await expect(main.getByRole('heading', { level: 1, name: 'Weight' })).toBeVisible();
	await expect(main).toContainText('1 of 29 days');
	const articles = main.getByRole('article');
	await expect(articles).toHaveCount(0);
	await openDetails(page);
	await expect(articles).toHaveCount(2);
	await expect(articles.first()).toContainText('70 kg added by hand, daily weight');
	await expect(articles.first()).toContainText('Date only');
	await expect(articles.last()).toContainText('72.5 kg Garmin, other weigh-in');
	await expect(articles.last()).toContainText('00:15:00');
	await expect(articles.last()).toContainText(/Body fat\s*20 %/);
	await expect(articles.last()).toContainText(/Fat mass\s*14.5 kg, calculated/);
	await expect(articles.last()).toContainText(/Bone mass\s*missing/);
	await expect(main).not.toContainText(/garmin-personal|synthetic/);
	expect(requests).toHaveLength(1);
	expect(requests[0].pathname).toBe('/api/measurements');
	expect(requests[0].searchParams.has('owner')).toBe(false);
	expect(requests[0].searchParams.get('to')).toBe('2024-02-29');
	expect(requests[0].searchParams.get('metrics')).toContain('fat_free_mass');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);

	await page.getByRole('link', { name: 'All measurements' }).press('Enter');
	await expect(main).toContainText('No measurements in the last 30 days');
	await page.locator('summary', { hasText: 'Nothing in the last 30 days' }).press('Enter');
	await main.getByRole('link', { name: 'Steps', exact: true }).press('Enter');
	await expect(main.getByRole('heading', { level: 1, name: 'Steps' })).toBeVisible();
	await openPicker(page);
	await page.keyboard.press('Tab');
	await expect(monthField(page)).toBeFocused();
	await asText(page);
	await monthField(page).fill('2024-02');
	await page.getByRole('button', { name: 'Show month' }).press('Enter');
	await expect(page).toHaveURL(/metric=steps&month=2024-02/);
	await expect(main).toContainText('1 of 29 days');
	await expect(main.getByRole('listitem').filter({ hasText: 'Thu 29 Feb' })).toContainText(/ 0$/);
	await expect(picker(page)).toBeFocused();
	await expect(monthField(page)).toBeHidden();
	await expect(main).not.toContainText('72.5 kg');
	await page.getByRole('link', { name: 'Previous month' }).press('Enter');
	await expect(main).toContainText('No readings this month');
	await expect(main).toContainText('0 of 31 days');
	await expect(page.getByRole('link', { name: 'Previous month' })).toBeFocused();
	await expect(monthField(page)).toHaveValue('2024-01');
	expect(requests.at(-1)?.searchParams.get('metrics')).toBe('steps');
	expect(requests.at(-1)?.searchParams.get('from')).toBe('2024-01-01');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
});

test('show every measurement as a tile from one request for 30 days', async ({ page }) => {
	await page.clock.setFixedTime(new Date('2026-12-30T12:00:00Z'));
	await page.setViewportSize({ width: 320, height: 800 });
	const requests: URL[] = [];
	await page.route('**/api/**', (route) => {
		requests.push(new URL(route.request().url()));
		if (requests.length === 1)
			return route.fulfill({ status: 500, json: { detail: 'synthetic detail' } });
		const day = '2026-12-29';
		return route.fulfill({
			json: [
				{ ...scale, day },
				{ ...fat, day },
				{ ...scale, day, metric: 'steps', definition: 'daily_total', unit: 'count', value: 0 }
			]
		});
	});
	await page.goto('/measurements?owner=123');
	const main = page.getByRole('main');
	await expect(main.getByRole('alert')).toContainText('Measurements could not load');
	await expect(main).not.toContainText(/synthetic detail|last 30 days/i);
	await main.getByRole('button', { name: 'Try again' }).press('Enter');
	const tile = main.getByRole('link', { name: /^Steps yesterday 0/ });
	await expect(tile).toBeVisible();
	await expect(main.getByRole('link', { name: /^Weight yesterday 72.5 kg/ })).toBeVisible();
	await expect(main.getByRole('link', { name: /^Body fat yesterday 20 %/ })).toBeVisible();
	await expect(main.getByRole('heading', { name: 'Heart' })).toHaveCount(0);
	expect(requests).toHaveLength(2);
	for (const url of requests) {
		expect(url.pathname).toBe('/api/measurements/daily');
		expect(url.searchParams.has('owner')).toBe(false);
		expect(url.searchParams.get('from')).toBe('2026-12-01');
		expect(url.searchParams.get('to')).toBe('2026-12-30');
		expect(url.searchParams.get('metrics')?.split(',')).toEqual(
			expect.arrayContaining(['weight', 'fat_free_mass', 'steps', 'sleep', 'hrv', 'session'])
		);
	}
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
	await tile.press('Enter');
	await expect(page).toHaveURL(/\/measurements\?metric=steps$/);
	await expect(main.getByRole('heading', { level: 1, name: 'Steps' })).toBeVisible();
	expect(requests).toHaveLength(3);
	expect(requests[2].searchParams.get('metrics')).toBe('steps');
});

test('retry a failed month and refresh a correction without changing filters', async ({ page }) => {
	const requests: string[] = [];
	await page.route('**/api/**', (route) => {
		requests.push(route.request().url());
		if (requests.length === 1) return route.fulfill({ status: 503 });
		const corrected = requests.length > 2;
		return route.fulfill({
			json: [{ ...scale, value: corrected ? 71 : 72.5, revision: corrected ? 2 : 1 }]
		});
	});
	await page.goto('/measurements?month=2024-02&metric=weight');
	const main = page.getByRole('main');
	await expect(main.getByRole('alert')).toContainText('History could not load');
	await page.getByRole('button', { name: 'Try again' }).press('Enter');
	await expect(main).toContainText('72.5 kg');
	await expect(picker(page)).toBeFocused();
	await openDetails(page);
	const article = main.getByRole('article');
	await expect(article).toContainText('72.5 kg');
	await openPicker(page);
	await page.getByRole('button', { name: 'Show month' }).press('Enter');
	await expect(article).toContainText('71 kg');
	await expect(main).not.toContainText('72.5 kg');
	await expect(picker(page)).toBeFocused();
	expect(requests).toEqual([requests[0], requests[0], requests[0]]);
});

test('keep the displayed month and accept a newly current text month after rollover', async ({
	page
}) => {
	const requests: (string | null)[] = [];
	await page.route('**/api/**', (route) => {
		requests.push(new URL(route.request().url()).searchParams.get('from'));
		return route.fulfill({ json: [] });
	});
	await page.clock.setFixedTime(new Date('2026-12-30T12:00:00Z'));
	await page.goto('/measurements?metric=weight');
	const month = monthField(page);
	await expect(month).toHaveValue('2026-12');
	await page.clock.setFixedTime(new Date('2027-01-02T12:00:00Z'));
	await openPicker(page);
	await page.getByRole('button', { name: 'Show month' }).press('Enter');
	await expect(page).toHaveURL(/month=2026-12/);
	await expect(month).toHaveValue('2026-12');
	await expect(month).toBeHidden();
	await openPicker(page);
	await asText(page);
	await month.fill('2027-01');
	await month.press('Enter');
	await expect(page).toHaveURL(/month=2027-01/);
	expect(requests).toEqual(['2026-12-01', '2026-12-01', '2027-01-01']);
});

test('keep a month typed while a refresh is pending', async ({ page }) => {
	await page.route('**/api/**', (route) => route.fulfill({ json: [] }));
	await page.goto('/measurements?month=2024-02&metric=weight');
	const main = page.getByRole('main');
	await expect(main).toContainText('No readings this month');
	const month = monthField(page);
	const pending = Promise.withResolvers<void>();
	await page.route('**/api/measurements?*', async (route) => {
		await pending.promise;
		await route.fulfill({ json: [scale] });
	});
	await openPicker(page);
	const refresh = page.waitForRequest('**/api/measurements?*');
	await page.getByRole('button', { name: 'Show month' }).press('Enter');
	await refresh;
	await expect(month).toBeHidden();
	await expect(picker(page)).toBeFocused();
	await openPicker(page);
	await month.fill('2023-05');
	pending.resolve();
	await expect(main).toContainText('72.5 kg');
	await expect(month).toBeVisible();
	await expect(month).toHaveValue('2023-05');
	await page.getByRole('button', { name: 'Show month' }).press('Enter');
	await expect(page).toHaveURL(/metric=weight&month=2023-05/);
});

test('keep validation feedback when a pending request adds filters to the URL', async ({
	page
}) => {
	await page.clock.setFixedTime(new Date('2024-02-29T10:00:00Z'));
	await page.route('**/api/**', (route) => route.fulfill({ json: [] }));
	await page.goto('/measurements?metric=weight');
	const main = page.getByRole('main');
	await expect(main).toContainText('No readings this month');
	const pending = Promise.withResolvers<Route>();
	await page.route('**/api/measurements?*', (route) => pending.resolve(route), { times: 1 });
	await openPicker(page);
	await page.getByRole('button', { name: 'Show month' }).press('Enter');
	const refresh = await pending.promise;
	const month = monthField(page);
	await asText(page);
	await month.fill('2024-13');
	await month.press('Enter');
	await expect(main.getByRole('alert')).toContainText('YYYY-MM');
	await refresh.fulfill({ json: [scale] });
	await expect(main).toContainText('72.5 kg');
	await expect(month).toBeVisible();
	await expect(month).toHaveValue('2024-13');
	await expect(month).toHaveAttribute('aria-invalid', 'true');
	await expect(main.getByRole('alert')).toContainText('YYYY-MM');
	await page.getByRole('link', { name: 'Previous month' }).press('Enter');
	await expect(month).toHaveValue('2024-01');
	await expect(main.getByRole('alert')).toHaveCount(0);
});

test('validate text months and retain keyboard focus across month changes', async ({ page }) => {
	const requests: string[] = [];
	await page.route('**/api/**', (route) => {
		requests.push(route.request().url());
		return route.fulfill({ json: [] });
	});
	await page.goto('/measurements?month=2024-02&metric=steps');
	const main = page.getByRole('main');
	const month = monthField(page);
	await openPicker(page);
	await expect(month).toHaveAccessibleDescription('(YYYY-MM)');
	await asText(page);
	async function rejectMonth(value: string, message: string) {
		await month.fill(value);
		await month.press('Enter');
		await expect(main.getByRole('alert')).toContainText(message);
		await expect(month).toBeFocused();
		await expect(month).toHaveAccessibleDescription(new RegExp(message));
		await expect(month).toHaveValue(value);
	}
	await rejectMonth('2024-2', 'YYYY-MM');
	await rejectMonth('2024-13', 'YYYY-MM');
	await rejectMonth('9999-12', 'current month or an earlier month');
	expect(requests).toHaveLength(1);
	await month.fill('2024-03');
	await month.press('Enter');
	await expect(main).toContainText('0 of 31 days');
	await expect(main.getByRole('alert')).toHaveCount(0);
	await expect(picker(page)).toBeFocused();
	await page.keyboard.press('Shift+Tab');
	const previous = page.getByRole('link', { name: 'Previous month' });
	await expect(previous).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(month).toHaveValue('2024-02');
	await expect(previous).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(month).toHaveValue('2024-01');
	await openPicker(page);
	await page.getByRole('link', { name: 'This month' }).press('Enter');
	await expect(page.getByRole('button', { name: 'Next month' })).toBeDisabled();
	await expect(picker(page)).toBeFocused();
	await previous.press('Enter');
	await page.getByRole('link', { name: 'Next month' }).press('Enter');
	await expect(page.getByRole('button', { name: 'Next month' })).toBeDisabled();
	await expect(picker(page)).toBeFocused();
});

for (const [metric, unit] of [
	['steps', 'count'],
	['active_energy', 'kcal']
]) {
	test(`show a daily summary for phone ${metric}`, async ({ page }) => {
		const phone = {
			...scale,
			source_id: 'synthetic-phone',
			metric,
			definition: 'daily_total',
			quality: 'daily_total',
			unit,
			value: 450
		};
		await page.route('**/api/**', (route) => route.fulfill({ json: [phone] }));
		await page.goto('/measurements?month=2024-02&metric=' + metric);
		await openDetails(page);
		const article = page.getByRole('article');
		await expect(article).toContainText('Daily summary · Europe/Warsaw');
		await expect(article).not.toContainText('00:15:00');
	});
}

test('failed reads do not report an empty month or expose the response', async ({ page }) => {
	await page.route('**/api/**', (route) =>
		route.fulfill({ status: 403, json: { detail: 'synthetic detail' } })
	);
	await page.goto('/measurements?month=2020-03&metric=sleep');
	await expect(page.getByRole('main')).toContainText('History could not load');
	await expect(page.getByRole('main')).not.toContainText(/synthetic detail|0 of 31 days/);
});

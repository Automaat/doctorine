import { expect, test, type Route } from '@playwright/test';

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
	await page.goto('/measurements?month=2024-02&owner=123');
	const main = page.getByRole('main');
	await expect(main).toContainText('1 of 29 days');
	const articles = main.getByRole('article');
	await expect(articles).toHaveCount(2);
	await expect(articles.first()).toContainText('70 kg Daily weight');
	await expect(articles.first()).toContainText('Date only');
	await expect(articles.last()).toContainText('72.5 kg');
	await expect(articles.last()).toContainText('00:15:00');
	await expect(articles.last()).toContainText('garmin-personal / synthetic');
	await expect(articles.last()).toContainText('20 % · reported');
	await expect(articles.last()).toContainText('14.5 kg · Calculated');
	await expect(articles.last()).toContainText('Missing');
	expect(requests[0].pathname).toBe('/api/measurements');
	expect(requests[0].searchParams.has('owner')).toBe(false);
	expect(requests[0].searchParams.get('to')).toBe('2024-02-29');
	expect(requests[0].searchParams.get('metrics')).toContain('fat_free_mass');
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
	const select = page.getByRole('combobox', { name: 'Measurement' });
	await select.focus();
	await select.press('s');
	await expect(select).toHaveValue('steps');
	await page.keyboard.press('Tab');
	await expect(page.getByLabel('Month', { exact: true })).toBeFocused();
	await page.getByRole('button', { name: 'Show history' }).press('Enter');
	await expect(main).toContainText('0 count');
	await expect(page.getByRole('button', { name: 'Show history' })).toBeFocused();
	await expect(main).toContainText('No reading');
	await expect(main).not.toContainText('72.5 kg');
	await page.getByRole('link', { name: 'Previous month' }).press('Enter');
	await expect(main).toContainText('No readings for this month');
	await expect(main).toContainText('0 of 31 days');
	await expect(page.getByRole('link', { name: 'Previous month' })).toBeFocused();
	await expect(page.getByLabel('Month', { exact: true })).toHaveValue('2024-01');
	expect(requests.at(-1)?.searchParams.get('metrics')).toBe('steps');
	expect(requests.at(-1)?.searchParams.get('from')).toBe('2024-01-01');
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
	await expect(page.getByRole('alert')).toContainText('History unavailable');
	const submit = page.getByRole('button', { name: 'Show history' });
	await submit.press('Enter');
	const article = page.getByRole('article');
	await expect(article).toContainText('72.5 kg');
	await expect(submit).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(article).toContainText('71 kg');
	await expect(article).not.toContainText('72.5 kg');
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
	await page.goto('/measurements');
	const month = page.getByLabel('Month', { exact: true });
	await expect(month).toHaveValue('2026-12');
	await page.clock.setFixedTime(new Date('2027-01-02T12:00:00Z'));
	await page.getByRole('button', { name: 'Show history' }).press('Enter');
	await expect(page).toHaveURL(/month=2026-12/);
	await expect(month).toHaveValue('2026-12');
	await month.evaluate((input: HTMLInputElement) => (input.type = 'text'));
	await month.fill('2027-01');
	await month.press('Enter');
	await expect(page).toHaveURL(/month=2027-01/);
	expect(requests).toEqual(['2026-12-01', '2026-12-01', '2027-01-01']);
});

test('keep drafts edited while a retry is pending', async ({ page }) => {
	await page.route('**/api/**', (route) => route.fulfill({ json: [] }));
	await page.goto('/measurements?month=2024-02&metric=weight');
	await expect(page.getByRole('main')).toContainText('No readings for this month');
	const submit = page.getByRole('button', { name: 'Show history' });
	const month = page.getByLabel('Month', { exact: true });
	const metric = page.getByRole('combobox', { name: 'Measurement' });
	const pending = Promise.withResolvers<void>();
	await page.route('**/api/measurements?*', async (route) => {
		await pending.promise;
		await route.fulfill({ json: [scale] });
	});
	const retry = page.waitForRequest('**/api/measurements?*');
	await submit.press('Enter');
	await retry;
	await month.fill('2023-05');
	await metric.selectOption('steps');
	pending.resolve();
	await expect(page.getByRole('article')).toContainText('72.5 kg');
	await expect(month).toHaveValue('2023-05');
	await expect(metric).toHaveValue('steps');
	await submit.press('Enter');
	await expect(page).toHaveURL(/metric=steps&month=2023-05/);
});

test('keep validation feedback when a pending request adds filters to the URL', async ({
	page
}) => {
	await page.clock.setFixedTime(new Date('2024-02-29T10:00:00Z'));
	await page.route('**/api/**', (route) => route.fulfill({ json: [] }));
	await page.goto('/measurements');
	const main = page.getByRole('main');
	await expect(main).toContainText('No readings for this month');
	const pending = Promise.withResolvers<Route>();
	await page.route('**/api/measurements?*', (route) => pending.resolve(route), { times: 1 });
	await page.getByRole('button', { name: 'Show history' }).press('Enter');
	const refresh = await pending.promise;
	const month = page.getByLabel('Month', { exact: true });
	await month.evaluate((input: HTMLInputElement) => (input.type = 'text'));
	await month.fill('2024-13');
	await month.press('Enter');
	await expect(main.getByRole('alert')).toContainText('YYYY-MM');
	await refresh.fulfill({ json: [scale] });
	await expect(main).toContainText('72.5 kg');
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
	const month = page.getByLabel('Month', { exact: true });
	await expect(month).toHaveAccessibleDescription('(YYYY-MM)');
	await month.evaluate((input: HTMLInputElement) => (input.type = 'text'));
	async function rejectMonth(value: string, message: string) {
		await month.fill(value);
		await month.press('Enter');
		await expect(page.getByRole('alert')).toContainText(message);
		await expect(month).toBeFocused();
		await expect(month).toHaveValue(value);
	}
	await rejectMonth('2024-2', 'YYYY-MM');
	await rejectMonth('2024-13', 'YYYY-MM');
	await rejectMonth('9999-12', 'current month or an earlier month');
	expect(requests).toHaveLength(1);
	await month.fill('2024-03');
	await month.press('Enter');
	await expect(page.getByRole('main')).toContainText('0 of 31 days');
	await expect(page.getByRole('alert')).toHaveCount(0);
	await expect(month).toBeFocused();
	await page.keyboard.press('Tab');
	await expect(page.getByRole('button', { name: 'Show history' })).toBeFocused();
	await page.keyboard.press('Tab');
	await page.keyboard.press('Enter');
	await expect(month).toHaveValue('2024-02');
	await page.keyboard.press('Enter');
	await expect(month).toHaveValue('2024-01');
	await page.getByRole('link', { name: 'This month' }).press('Enter');
	await expect(month).toBeFocused();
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
	await expect(page.getByRole('main')).toContainText('History unavailable');
	await expect(page.getByRole('main')).not.toContainText(/synthetic detail|0 of 31 days/);
});

import { expect, test } from '@playwright/test';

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
	await expect(main).toContainText('No reading');
	await expect(main).not.toContainText('72.5 kg');
	await page.getByRole('link', { name: 'Previous month' }).press('Enter');
	await expect(main).toContainText('No readings for this month');
	await expect(main).toContainText('0 of 31 days');
	expect(requests.at(-1)?.searchParams.get('metrics')).toBe('steps');
	expect(requests.at(-1)?.searchParams.get('from')).toBe('2024-01-01');
});

test('failed reads do not report an empty month or expose the response', async ({ page }) => {
	await page.route('**/api/**', (route) =>
		route.fulfill({ status: 403, json: { detail: 'synthetic detail' } })
	);
	await page.goto('/measurements?month=2020-03&metric=sleep');
	await expect(page.getByRole('main')).toContainText('History unavailable');
	await expect(page.getByRole('main')).not.toContainText(/synthetic detail|0 of 31 days/);
});

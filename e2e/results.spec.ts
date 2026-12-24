import { expect, test } from '@playwright/test';

test('a marker leads from Today to its history and back to the exam', async ({ page, request }) => {
	const key = `e2e_marker_${crypto.randomUUID().replaceAll('-', '').slice(0, 12)}`;
	const name = `Synthetic ${key}`;
	const save = (exam_date: string, value_numeric: number) =>
		request.post('/api/examinations', {
			data: {
				title: `Synthetic ${exam_date}`,
				exam_date,
				results: [
					{ test_key: key, name, value_numeric, unit: 'U/l', reference_min: 10, reference_max: 40 }
				]
			}
		});
	expect((await save('2098-01-10', 25)).status()).toBe(201);
	expect((await save('2099-03-10', 55)).status()).toBe(201);

	await page.goto('/');
	const flagged = page.getByRole('link', { name: new RegExp(name) });
	await expect(flagged).toContainText('Above range');
	await expect(flagged).toContainText('55 U/l');
	await expect(flagged).toContainText('range 10–40');
	await flagged.click();

	await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toHaveText(name);
	await expect(page.getByRole('img', { name: new RegExp(name) })).toBeVisible();
	await expect(page.getByRole('link', { name: '10 Jan 2098' })).toBeVisible();
	await page.getByRole('link', { name: '10 Mar 2099' }).click();
	await expect(page.getByRole('main').getByRole('link', { name: new RegExp(name) })).toBeVisible();

	await page.goto('/results');
	await page.getByRole('searchbox', { name: 'Find a marker' }).fill(key.toUpperCase());
	await expect(page.getByRole('main').getByRole('link', { name: / range / })).toHaveCount(1);
	await page.getByRole('searchbox', { name: 'Find a marker' }).fill('no such marker');
	await expect(page.getByText('Nothing matches').first()).toBeVisible();

	expect((await page.goto('/results/unknown_marker'))?.status()).toBe(404);
	await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
});

test('Today shows recent measurements and survives a failed device read', async ({ page }) => {
	const today = new Date();
	const day = (back: number) => {
		const date = new Date(today);
		date.setDate(date.getDate() - back);
		return [
			date.getFullYear(),
			String(date.getMonth() + 1).padStart(2, '0'),
			String(date.getDate()).padStart(2, '0')
		].join('-');
	};
	const sleep = (back: number, value: number) => ({
		day: day(back),
		metric: 'sleep',
		definition: 'total',
		unit: 'min',
		value,
		source_id: 'garmin-personal',
		profile: 'synthetic',
		priority: 10,
		sample_id: `sleep-${back}`,
		revision: 1,
		quality: 'measured',
		observed_at: null
	});
	await page.route('**/api/measurements/daily?*', (route) =>
		route.fulfill({ json: [sleep(1, 452), sleep(2, 420), sleep(9, 400)] })
	);
	await page.goto('/');
	const tile = page.getByRole('link', { name: /^Sleep/ });
	await expect(tile).toContainText('7 h 32 min');
	await expect(tile).toContainText('yesterday');
	await expect(tile).toHaveAttribute('href', '/measurements?metric=sleep');

	await page.unroute('**/api/measurements/daily?*');
	await page.route('**/api/measurements/daily?*', (route) => route.fulfill({ status: 503 }));
	await page.reload();
	await expect(page.getByText('Measurements could not load')).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Follow-up plan' })).toBeVisible();
});

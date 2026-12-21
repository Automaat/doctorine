import { expect, test } from '@playwright/test';

const day = '2026-03-29';
const weight = {
	day,
	metric: 'weight',
	definition: 'body_mass',
	unit: 'kg',
	value: 70,
	observed_at: null,
	source_id: 'manual',
	profile: '',
	priority: 0,
	quality: 'manual',
	sample_id: '4',
	revision: 1
};
const scale = {
	...weight,
	value: 72,
	source_id: 'scale',
	priority: 10,
	profile: 'synthetic',
	quality: 'measured',
	observed_at: '2026-03-28T23:15:00Z',
	timezone: 'Europe/Warsaw',
	revision: 2
};
const sleep = {
	...scale,
	metric: 'sleep',
	definition: 'total',
	unit: 'min',
	value: 411,
	source_id: 'band',
	sample_id: 'night',
	observed_at: '2026-03-28T21:00:00Z',
	ended_at: '2026-03-29T05:00:00Z'
};
const night = {
	day,
	room_id: 'east',
	start: '2026-03-28T22:00:00+01:00',
	end: '2026-03-29T07:00:00+02:00',
	fallback: false,
	sleep_source_id: 'band',
	sleep_profile: 'synthetic',
	sleep_sample_id: 'night',
	average_ppm: null,
	peak_ppm: 800,
	covered_seconds: 0,
	duration_seconds: 28800
};
const fixtures: Record<string, unknown[]> = {
	'/api/measurements': [weight, scale, sleep],
	'/api/measurements/daily': [weight, sleep, { ...scale, day: '2026-03-22', value: 71 }],
	'/api/measurements/health': [
		{ ...scale, state: 'missing', last_success: '2026-03-27T09:00:00Z', lag_seconds: 180000 }
	],
	'/api/home-assistant/nights': [night],
	'/api/weekly/plan': [
		{
			id: 9,
			requirements: [['test']],
			candidates: [],
			reason: 'Scheduled review',
			today: day,
			due_on: day
		}
	],
	'/api/treatment-events': [
		{ id: 3, name: 'Example', kind: 'change', revision: 2, effective_on: day }
	],
	'/api/experiments': [
		{
			id: 2,
			plan: {
				habit: 'walk',
				outcome: 'energy',
				start_on: '2026-03-23',
				order: 'ABBA',
				time_zone: 'Europe/Warsaw'
			},
			end_on: '2026-04-19',
			last_due: day,
			entries: { [day]: { score: 5, adhered: true } },
			all: { reason: 'Week 1 has fewer than 5 entries.' },
			unflagged: { reason: 'Week 1 has fewer than 5 entries.' }
		}
	]
};

test('never falls back to legacy orders when plan ownership is ambiguous', async ({ page }) => {
	const paths: string[] = [];
	await page.route('**/api/**', (route) => {
		const path = new URL(route.request().url()).pathname;
		paths.push(path);
		if (path === '/api/weekly/plan') return route.fulfill({ status: 403 });
		if (path === '/api/test-orders') return route.fulfill({ json: fixtures['/api/weekly/plan'] });
		return route.fulfill({ json: path === '/api/measurements/daily' ? [weight] : [] });
	});
	await page.goto('/weekly?end=' + day);
	await expect(page.getByRole('main')).toContainText('Follow-ups unavailable.');
	await expect(page.locator('#day-' + day)).toContainText('Weight · 70 kg');
	expect(paths).toContain('/api/weekly/plan');
	expect(paths).not.toContain('/api/test-orders');
});

test('preserves the plan and an explicit decision when the integration is unavailable', async ({
	page
}) => {
	await page.route('**/api/**', (route) => {
		const path = new URL(route.request().url()).pathname;
		if (path === '/api/home-assistant/nights') return route.fulfill({ status: 503 });
		if (path === '/api/experiments')
			return route.fulfill({
				json: [
					{
						...(fixtures[path][0] as object),
						decision: 'repeat',
						stopped_on: day,
						all: { reason: 'Stopped early.' },
						unflagged: { reason: 'Stopped early.' }
					}
				]
			});
		return route.fulfill({ json: path === '/api/weekly/plan' ? fixtures[path] : [] });
	});
	await page.goto('/weekly?end=' + day);
	const main = page.getByRole('main');
	await expect(main).toContainText('Room history unavailable.');
	await expect(main).toContainText('No sync history.');
	await expect(main).toContainText('Scheduled review · Due today');
	await expect(main).toContainText('Decision · repeat');
	await expect(main).toContainText('0/7 days');
	await expect(main).not.toContainText('0 kg');
});

test('queries the selected fourteen calendar days without treating fallback as sleep', async ({
	page
}) => {
	await page.route('**/api/**', (route) => {
		const url = new URL(route.request().url());
		if (url.pathname === '/api/home-assistant/nights')
			return route.fulfill({
				json: [
					{
						...night,
						fallback: true,
						day: url.searchParams.get('to'),
						average_ppm: 740
					}
				]
			});
		return route.fulfill({ json: [] });
	});
	await page.goto('/weekly?end=' + day);
	await expect(page.getByRole('main')).toContainText('Fallback window, no measured sleep interval');
	await expect(page.getByRole('main')).not.toContainText('During sleep');
	await page.getByLabel('Week ending').fill('2026-01-03');
	const request = page.waitForRequest((req) => req.url().includes('/api/measurements/daily?'));
	await page.getByRole('button', { name: 'Show week' }).click();
	const query = new URL((await request).url()).searchParams;
	expect(query.get('from')).toBe('2025-12-21');
	expect(query.get('to')).toBe('2026-01-03');
	expect(query.get('metrics')).not.toContain('co2');
	await expect(page.locator('#day-2026-01-03')).toContainText('Average 740 ppm');
});

for (const width of [320, 768, 1280]) {
	test('weekly review at ' + width + 'px', async ({ page }) => {
		await page.setViewportSize({ width, height: 800 });
		await page.route('**/api/**', (route) =>
			route.fulfill({ json: fixtures[new URL(route.request().url()).pathname] ?? [] })
		);
		await page.goto('/weekly?end=' + day);
		const main = page.getByRole('main');
		await expect(main.getByRole('heading', { name: 'Weekly review' })).toBeVisible();
		await expect(main.getByRole('link', { name: 'Follow up · test' })).toHaveAttribute(
			'href',
			'/#order-9'
		);
		await expect(main).toContainText('Scheduled review · Due today');
		await expect(main).toContainText('Week 1 has fewer than 5 entries.');
		await expect(main).toContainText('1/7 logged');
		await expect(main).toContainText('Delayed (24h or more)');
		await expect(main.getByRole('link', { name: /Example/ })).toHaveAttribute(
			'href',
			'/treatments#event-3'
		);
		const latest = page.locator('#day-' + day);
		await expect(latest).toContainText('During sleep · No average · Peak 800 ppm');
		await expect(latest).toContainText('Sleep · 411 min');
		await expect(latest).toContainText('Source changed · Weight');
		await expect(main).toContainText('Change -1 kg · 1 paired');
		await latest.getByLabel('Weigh-in for ' + day).selectOption({ index: 1 });
		await expect(main).toContainText('Change +1 kg · 1 paired');
		await expect(latest).not.toContainText('Source changed');
		await latest.getByText(/Sources and gaps/).click();
		await expect(latest).toContainText('Revision 2 (corrected)');
		expect(await main.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	});
}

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

for (const [status, message] of [
	[403, 'Follow-up ownership cannot be verified for this account.'],
	[503, 'Could not load follow-ups. Please try again.']
] as const) {
	test(`handles plan error ${status} without requesting legacy orders`, async ({ page }) => {
		const paths: string[] = [];
		await page.route('**/api/**', (route) => {
			const path = new URL(route.request().url()).pathname;
			paths.push(path);
			if (path === '/api/weekly/plan')
				return route.fulfill({ status, json: { detail: 'Synthetic private detail' } });
			return route.fulfill({ json: path === '/api/measurements/daily' ? [weight] : [] });
		});
		await page.goto('/weekly?end=' + day);
		const main = page.getByRole('main');
		await expect(main).toContainText(message);
		await expect(main).not.toContainText('Synthetic private detail');
		await expect(main).not.toContainText('No open follow-ups');
		await expect(page.locator('#day-' + day)).toContainText('Weight · 70 kg');
		expect(paths).toContain('/api/weekly/plan');
		expect(paths).not.toContain('/api/test-orders');
	});
}

test.describe('browser ahead of the device', () => {
	test.use({ timezoneId: 'Pacific/Kiritimati' });

	test('keeps Warsaw records but compares only finished weekdays', async ({ page }) => {
		await page.clock.setFixedTime(new Date('2026-03-29T11:00:00Z'));
		const daily = [
			['2026-03-21', 4000, 20],
			['2026-03-22', 9000, 90],
			['2026-03-23', 8000, 80],
			['2026-03-28', 5000, 30],
			[day, 600, 5]
		] as const;
		let rows = daily.flatMap(([date, steps, minutes]) => {
			const reading = { ...scale, day: date, observed_at: date + 'T10:15:00Z' };
			return [
				{
					...reading,
					sample_id: 'steps-' + date,
					metric: 'steps',
					definition: 'daily_total',
					unit: 'count',
					value: steps
				},
				{
					...reading,
					sample_id: 'training-' + date,
					metric: 'session',
					definition: 'training_duration',
					unit: 'min',
					value: minutes,
					ended_at: new Date(Date.parse(reading.observed_at) + minutes * 60000).toISOString()
				}
			];
		});
		await page.route('**/api/**', (route) =>
			route.fulfill({
				json: new URL(route.request().url()).pathname === '/api/measurements/daily' ? rows : []
			})
		);
		await page.goto('/weekly');
		await expect(page.getByLabel('Week ending')).toHaveValue('2026-03-30');
		await expect(page.getByRole('main')).toContainText('No open follow-ups.');
		const card = (name: string) =>
			page.getByRole('article').filter({ has: page.getByRole('heading', { name, exact: true }) });
		await expect(card('Steps')).toContainText('5,000 · 1/5 days');
		await expect(card('Steps')).toContainText('Previous · 4,000 · 1/5 days');
		await expect(card('Steps')).toContainText('Change +1,000 · 1 paired');
		await expect(card('Training')).toContainText('30 min · 1/5 days');
		await expect(card('Training')).toContainText('Previous · 20 min · 1/5 days');
		await expect(card('Training')).toContainText('Change +10 min · 1 paired');
		await expect(card('Training')).toContainText(day);
		const record = page.locator('#day-' + day);
		await expect(record).toContainText('Steps · 600');
		await record.getByText(/Sources and gaps/).click();
		await expect(record).toContainText('Training · 5 min');

		// Before the first session sync, the steps reading still marks this device day as open.
		rows = rows.filter((row) => row.sample_id !== 'training-' + day);
		await page.reload();
		await expect(record).toContainText('Steps · 600');
		await expect(record).not.toContainText('Training · 5 min');
		await expect(card('Training')).toContainText('30 min · 1/5 days');
		await expect(card('Training')).toContainText('Previous · 20 min · 1/5 days');
		await expect(card('Training')).toContainText('Change +10 min · 1 paired');
	});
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

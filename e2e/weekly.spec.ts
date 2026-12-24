import { expect, test, type Locator, type Page } from '@playwright/test';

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

/** One day of the table. Its button opens the sources, gaps, bedroom air and other weigh-ins. */
const recordOf = (page: Page, date: string) => page.locator('#day-' + date);

async function open(record: Locator) {
	await record.getByRole('button').click();
	await expect(record.getByRole('button')).toHaveAttribute('aria-expanded', 'true');
}

/** One measurement of an opened day. */
const measurement = (record: Locator, name: string) =>
	record.locator('dl > div').filter({ has: record.page().getByText(name, { exact: true }) });

/** One measurement's weekly average with its change. */
const average = (page: Page, name: string) =>
	page
		.getByRole('main')
		.getByRole('listitem')
		.filter({ has: page.getByText(name, { exact: true }) });

/** Opens the table with the day counts behind each average. */
const openMethod = (page: Page) =>
	page.getByRole('main').getByText('Averages and comparison', { exact: true }).click();

for (const [status, message] of [
	[403, 'The follow-up plan is not available for this account'],
	[503, 'Could not load follow-ups. Please try again']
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
		const record = recordOf(page, day);
		await expect(record.getByRole('cell', { name: '70', exact: true })).toBeVisible();
		await open(record);
		await expect(measurement(record, 'Weight')).toContainText('70 kg');
		expect(paths).toContain('/api/weekly/plan');
		expect(paths).not.toContain('/api/test-orders');
		await expect(main.getByRole('button', { name: 'Show summary' })).toBeVisible();
		expect(paths).not.toContain('/api/journal/comparisons');
	});
}

test.describe('browser ahead of the device', () => {
	test.use({ timezoneId: 'Pacific/Kiritimati' });

	/**
	 * The second half drops the day's training. Before the first session sync, the steps reading
	 * still marks this device day as open.
	 */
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
		const main = page.getByRole('main');
		await expect(main).toContainText('24 Mar – 30 Mar 2026 · today is still in progress');
		await main.getByRole('button', { name: 'Choose a date' }).click();
		await expect(page.getByLabel('Week ending')).toHaveValue('2026-03-30');
		await page.keyboard.press('Escape');
		await expect(main).toContainText('No open follow-ups.');
		const averages = async () => {
			await expect(average(page, 'Steps')).toContainText('5,000');
			await expect(average(page, 'Steps')).toContainText('change +1,000');
			await expect(average(page, 'Training')).toContainText('30 min');
			await expect(average(page, 'Training')).toContainText('change +10 min');
			await openMethod(page);
			await expect(main.getByRole('row', { name: 'Steps 1/5 4,000 (1/5) 1' })).toBeVisible();
			await expect(main.getByRole('row', { name: 'Training 1/5 20 min (1/5) 1' })).toBeVisible();
			await expect(main).toContainText(
				'Steps and training skip days still in progress: Sun 29 Mar, Mon 30 Mar.'
			);
		};
		await averages();
		const record = recordOf(page, day);
		await expect(record.getByRole('cell', { name: '600', exact: true })).toBeVisible();
		await open(record);
		await expect(measurement(record, 'Steps')).toContainText('600');
		await expect(measurement(record, 'Training')).toContainText('5 min');
		await expect(measurement(record, 'Training')).toContainText('12:15–12:20 · time in Warsaw');

		rows = rows.filter((row) => row.sample_id !== 'training-' + day);
		await page.reload();
		await open(record);
		await expect(measurement(record, 'Steps')).toContainText('600');
		await expect(measurement(record, 'Training')).toHaveCount(0);
		await expect(record).toContainText(/No data · .*Training/);
		await averages();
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
	const sources = main.getByRole('group').filter({ hasText: 'Data sources' });
	await sources.getByText('Data sources', { exact: true }).click();
	await expect(sources.getByText('Could not load bedroom air readings')).toBeVisible();
	await expect(sources.getByText('No device is connected')).toBeVisible();
	const next = main.getByRole('listitem').filter({ hasText: 'Scheduled review' });
	await expect(next).toContainText('Due today');
	const habit = main.getByRole('listitem').filter({ hasText: 'Walk for 10 minutes after lunch' });
	await expect(habit).toContainText('Repeat it');
	await openMethod(page);
	await expect(main.getByRole('row', { name: 'Weight 0/7 — (0/7) 0' })).toBeVisible();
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
	const main = page.getByRole('main');
	await open(recordOf(page, day));
	await expect(main).toContainText('fixed hours, as no sleep was measured');
	await expect(main).not.toContainText('during sleep');
	await main.getByRole('button', { name: 'Choose a date' }).click();
	await page.getByLabel('Week ending').fill('2026-01-03');
	const request = page.waitForRequest((req) => req.url().includes('/api/measurements/daily?'));
	await page.getByRole('button', { name: 'Show week' }).click();
	const query = new URL((await request).url()).searchParams;
	expect(query.get('from')).toBe('2025-12-21');
	expect(query.get('to')).toBe('2026-01-03');
	expect(query.get('metrics')).not.toContain('co2');
	await open(recordOf(page, '2026-01-03'));
	await expect(measurement(recordOf(page, '2026-01-03'), 'Bedroom air')).toContainText(
		'average 740 ppm'
	);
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
		await expect(main.getByRole('link', { name: 'Scheduled review' })).toHaveAttribute(
			'href',
			'/#order-9'
		);
		await expect(main.getByText('Due today')).toBeVisible();
		await expect(
			main.getByRole('listitem').filter({ hasText: 'Walk for 10 minutes after lunch' })
		).toContainText(/entries this week\s+1\s+of\s+7/);

		const latest = recordOf(page, day);
		await expect(latest).toContainText('6 h 51 min');
		await expect(latest).toContainText('new source');
		await open(latest);
		await expect(measurement(latest, 'Sleep')).toContainText('6 h 51 min');
		await expect(measurement(latest, 'Bedroom air')).toContainText('CO₂ no average, peak 800 ppm');
		await expect(measurement(latest, 'Bedroom air')).toContainText('during sleep');
		await expect(latest).toContainText('New source from this day · Weight');
		await expect(average(page, 'Weight')).toContainText('change −1');
		await latest.getByLabel('Weigh-in to use, in this view only').selectOption({ index: 1 });
		await expect(average(page, 'Weight')).toContainText('change +1');
		await expect(latest).not.toContainText(/new source/i);
		await expect(measurement(latest, 'Weight')).toContainText('corrected');

		await openMethod(page);
		await expect(main.getByRole('row', { name: 'Weight 1/7 71 kg (1/7) 1' })).toBeVisible();
		await main.getByText('Treatment changes', { exact: true }).click();
		await expect(main.getByRole('link', { name: /Example/ })).toHaveAttribute(
			'href',
			'/treatments#event-3'
		);
		await main.getByText('Data sources', { exact: true }).click();
		await expect(main).toContainText('Weight · no new data · last synced 27 Mar 2026');
		expect(await main.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	});
}

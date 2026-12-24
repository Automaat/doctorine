import { expect, test } from '@playwright/test';
import type { Experiment } from '../src/lib/experiments';

test.describe.configure({ mode: 'default' });

test('mobile check-in, correction and early decision survive reload', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 812 });
	const toast = page.getByRole('region', { name: 'Notifications' });
	await page.goto('/experiments');
	const add = page.getByRole('button', { name: 'New experiment' });
	const habit = page.getByRole('radio', { name: 'Read for 15 minutes before bed' });
	await expect(async () => {
		if (await add.isVisible()) await add.click();
		await expect(habit).toBeVisible({ timeout: 1_000 });
	}).toPass();
	await page.getByRole('button', { name: 'Start experiment' }).click();
	await expect(page.getByText('Pick one habit')).toBeVisible();
	await habit.check();
	await page.getByText('More settings', { exact: true }).click();
	await page.getByLabel('I rate each day the next morning').uncheck();
	await page.getByRole('button', { name: 'Start experiment' }).click();
	await expect(page.getByRole('heading', { name: 'Today’s check-in' })).toBeVisible();

	const started = Date.now();
	await page.getByRole('radio', { name: '8', exact: true }).check();
	await page.getByRole('radio', { name: 'Yes', exact: true }).check();
	await page.getByRole('button', { name: 'Save check-in' }).click();
	await expect(toast.getByText('Check-in saved')).toBeVisible();
	expect(Date.now() - started).toBeLessThan(60_000);

	await page.reload();
	await expect(page.getByRole('radio', { name: '8', exact: true })).toBeChecked();
	await page.getByRole('radio', { name: '7', exact: true }).check();
	await page.getByText('Add details', { exact: true }).click();
	await page.getByLabel('Anything unusual that day?').fill('Travel');
	await page.getByLabel('Mood, from 1 to 10').selectOption('6');
	await page.getByRole('button', { name: 'Update check-in' }).click();
	await expect(toast.getByText('Check-in saved')).toBeVisible();
	await page.getByText('Numbers so far', { exact: true }).click();
	await expect(page.getByRole('cell', { name: '7.00 (1)' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Save decision' })).toHaveCount(0);

	await page.getByRole('button', { name: 'Stop early' }).click();
	await page.getByRole('button', { name: 'Stop experiment' }).click();
	await page.getByRole('radio', { name: 'Repeat it' }).check();
	await page.getByRole('button', { name: 'Save decision' }).click();
	await expect(toast.getByText('Decision saved')).toBeVisible();
	await page.reload();
	const main = page.getByRole('main');
	await expect(main.getByText('Your decision: Repeat it')).toBeVisible();
	await expect(main.getByText('Stopped early.')).toBeVisible();
	await expect(main).not.toContainText(/met the improvement|fell short/);
	await expect(main.getByRole('button', { name: /check-in|decision/ })).toHaveCount(0);
	await main.getByText('All entries', { exact: true }).click();
	await expect(
		main.getByRole('listitem').filter({ hasText: 'Morning energy 7 · Mood 6 · followed · Travel' })
	).toBeVisible();
	expect(await main.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
});

test('plan is immutable, only due days allow entries and stale writes fail', async ({
	request
}) => {
	const plan = {
		habit: 'reading',
		outcome: 'energy',
		threshold: 1,
		previous_day: true,
		time_zone: 'Pacific/Kiritimati'
	};
	const created = await request.post('/api/experiments', { data: plan });
	expect(created.status()).toBe(201);
	const x: Experiment = await created.json();
	expect(['ABBA', 'BAAB']).toContain(x.plan.order);
	expect(x.last_due < x.plan.start_on).toBe(true);
	const path = '/api/experiments/' + x.id;
	const update = (data: object) => request.post(path, { data: { version: x.version, ...data } });
	expect((await update({ threshold: 2 })).status()).toBe(400);
	expect((await update({ date: x.today, entry: { score: 8, adhered: true } })).status()).toBe(422);
	expect((await update({ decision: 'keep' })).status()).toBe(422);
	expect((await update({ stop: true })).status()).toBe(200);
	expect((await update({ decision: 'keep' })).status()).toBe(409);
	expect(
		(await request.post('/api/experiments', { data: { ...plan, habit: 'medication' } })).status()
	).toBe(422);
});

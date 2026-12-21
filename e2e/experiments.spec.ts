import { expect, test } from '@playwright/test';
import type { Experiment } from '../src/lib/experiments';

test.describe.configure({ mode: 'default' });

test('mobile check-in, correction and early decision survive reload', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/experiments');
	if (await page.getByRole('button', { name: 'New plan' }).isVisible()) {
		await page.getByRole('button', { name: 'New plan' }).click();
	}
	await page.getByLabel('Rate the previous').uncheck();
	await page.getByRole('button', { name: 'Start experiment' }).click();
	await expect(page.getByText('Daily check-in')).toBeVisible();

	const started = Date.now();
	await page.getByText('8', { exact: true }).click();
	await page.getByLabel('Yes', { exact: true }).check();
	await page.getByRole('button', { name: 'Save check-in' }).click();
	await expect(page.getByText('Check-in saved.')).toBeVisible();
	expect(Date.now() - started).toBeLessThan(60_000);

	await page.reload();
	await expect(page.getByRole('radio', { name: '8', exact: true })).toBeChecked();
	await page.getByText('7', { exact: true }).click();
	await page.getByLabel('Confounder').fill('Travel');
	await page.getByLabel('Mood ·').fill('6');
	await page.getByRole('button', { name: 'Update check-in' }).click();
	await expect(page.getByRole('cell', { name: '7.00 (1)' })).toBeVisible();
	await page.getByRole('button', { name: 'Stop early' }).click();
	await page.getByRole('button', { name: 'Confirm stop' }).click();
	await page.getByLabel('Your final decision').selectOption('repeat');
	await page.getByRole('button', { name: 'Save decision' }).click();
	await expect(page.getByText('Decision saved.')).toBeVisible();
	await page.reload();
	await expect(page.getByText('Your decision · repeat')).toBeVisible();
	await expect(page.getByText('No conclusion. Stopped early.')).toHaveCount(2);
	await page.getByText('Diary · 1 of 28 days').click();
	await expect(page.getByText('Followed · Travel')).toBeVisible();
	await expect(page.getByText('Mood 6')).toBeVisible();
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

import { expect, test } from '@playwright/test';

// Exercises the coach-ordered test loop end-to-end: the coach creates an order,
// the user enters a matching examination, and the order auto-completes.
test('a matching examination auto-completes a coach order', async ({ request }) => {
	const key = `e2e_marker_order_${test.info().retry}`;

	const created = await request.post('/api/test-orders', {
		data: { test_keys: [key], reason: 'baseline before volume' }
	});
	expect(created.status()).toBe(201);
	const order = (await created.json()) as { id: number; status: string; requested_on: string };
	expect(order.status).toBe('requested');

	// It shows up as pending.
	const pending = await request.get('/api/test-orders?status=requested');
	const pendingList = (await pending.json()) as Array<{ id: number }>;
	expect(pendingList.some((o) => o.id === order.id)).toBe(true);

	// User enters results covering the order's keys.
	const exam = await request.post('/api/examinations', {
		data: {
			title: 'E2E order fulfillment',
			exam_date: order.requested_on,
			results: [{ test_key: key, name: 'E2E Marker', value_numeric: 50 }]
		}
	});
	expect(exam.status()).toBe(201);
	const examId = ((await exam.json()) as { id: number }).id;

	// The order is now completed and linked to the examination.
	const completed = await request.get('/api/test-orders?status=completed');
	const completedList = (await completed.json()) as Array<{
		id: number;
		status: string;
		examination_id: number | null;
	}>;
	const fulfilled = completedList.find((o) => o.id === order.id);
	expect(fulfilled).toBeTruthy();
	expect(fulfilled?.status).toBe('completed');
	expect(fulfilled?.examination_id).toBe(examId);
});

test('a follow-up stays optional until enabled and can be completed manually', async ({ page }) => {
	const name = 'Synthetic check ' + crypto.randomUUID();
	await page.goto('/');
	await page.getByRole('button', { name: 'Add follow-up' }).click();
	const form = page.getByRole('form', { name: 'New follow-up' });
	await form.getByRole('combobox', { name: 'Start from a suggestion' }).selectOption('Blood count');
	await expect(form.getByRole('button', { name: 'Remove Hemoglobina' })).toBeVisible();
	await form.getByLabel('Required results').fill('Płytki krwi');
	await form.getByLabel('Required results').press('Enter');
	await expect(form.getByRole('button', { name: /^Remove / })).toHaveCount(5);
	await form.getByLabel('Name or reason').fill(name);
	await form.getByLabel('Repeat after completion').fill('0');
	await form.getByLabel('Preparation instructions').fill('Synthetic instruction');
	await form.getByText('More options').click();
	await form.getByLabel('Confirm manually only').check();
	const created = page.waitForRequest(
		(request) => request.method() === 'POST' && request.url().endsWith('/api/test-orders')
	);
	await form.getByRole('button', { name: 'Enable plan' }).click();
	expect((await created).postDataJSON()).toMatchObject({
		reason: name,
		source: 'user',
		manual_only: true,
		requirements: [['hemoglobina'], ['erytrocyty'], ['hematokryt'], ['leukocyty'], ['plytki_krwi']]
	});
	const item = page.getByRole('main').getByRole('listitem').filter({ hasText: name });
	await expect(item).toContainText('No due date');
	await item.getByText(name, { exact: true }).click();
	await expect(item).toContainText('Synthetic instruction');
	await item.getByText('Defer or complete', { exact: true }).click();
	const date = item.getByLabel('Completed without a result');
	await date.fill((await date.getAttribute('max'))!);
	await item.getByRole('button', { name: 'Mark as done' }).click();
	await expect(item).toHaveCount(0);
	await page.getByRole('button', { name: 'View plan history' }).click();
	await expect(item.filter({ hasText: 'completed' })).toHaveCount(1);
});

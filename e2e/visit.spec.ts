import { expect, test } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { PDFDocument, PageSizes } from 'pdf-lib';

test('requires a session and prevents caching through the frontend proxy', async ({
	request,
	playwright,
	baseURL
}) => {
	const path = '/api/visit-summary?from=2026-03-01&to=2026-03-31';
	const anonymous = await playwright.request.newContext({
		baseURL,
		storageState: { cookies: [], origins: [] }
	});
	try {
		expect((await anonymous.get(path)).status()).toBe(401);
	} finally {
		await anonymous.dispose();
	}
	const response = await request.get(path);
	expect(response.status()).toBe(200);
	expect(response.headers()['cache-control']).toBe('private, no-store');
	expect(await response.json()).toMatchObject({ pressure: null });
});

const result = {
	id: 1,
	examination_id: 7,
	exam_date: '2026-03-01',
	name: 'Żelazo',
	test_key: 'zelazo',
	value_numeric: 0,
	value_prefix: null,
	value_text: null,
	unit: 'µg/dl',
	reference_min: 0,
	reference_max: 12.25,
	source_hash: null
};

test('previews and downloads the same local A4 page and invalidates it on edits', async ({
	page
}) => {
	const requests: string[] = [];
	await page.route('**/api/visit-summary?*', async (route) => {
		requests.push(route.request().url());
		await route.fulfill({
			json: {
				results: [
					{
						...result,
						id: 2,
						examination_id: 8,
						exam_date: '2026-03-31',
						value_numeric: 15.5,
						source_document_id: 9,
						source_page: 3,
						source_reference: '<16'
					},
					result
				],
				events: [
					{
						id: 1,
						revision: 2,
						effective_on: '2026-03-05',
						kind: 'change',
						name: 'Przykład',
						instructions: 'Po posiłku',
						document_id: 4
					}
				],
				orders: [
					{
						id: 4,
						revision: 1,
						reason: 'Kontrola',
						requirements: [['crp', 'crp_ilosciowo']],
						due_on: null
					}
				],
				pressure: { count: 3, days: 2, period_days: 31, mean_systolic: 120.3, mean_diastolic: 70 }
			}
		});
	});
	expect((await page.goto('/visit'))?.status()).toBe(200);
	await page.getByText('How this PDF is made').click();
	const license = await page
		.getByRole('link', { name: 'DejaVu font license' })
		.getAttribute('href');
	expect(license).toBeTruthy();
	const notice = await page.request.get(license!);
	expect(notice.status()).toBe(200);
	expect(await notice.text()).toContain('Bitstream Vera Fonts Copyright');
	await page.getByRole('radio', { name: 'Custom' }).check({ force: true });
	await page.getByLabel('From', { exact: true }).fill('2026-03-01');
	await page.getByLabel('To', { exact: true }).fill('2026-03-31');
	await page.getByLabel(/Include blood pressure/).check();
	await page.getByText('Load records').click();
	await page.getByLabel('Question 1').fill('Zażółć gęślą jaźń?');
	await page.getByText('Preview PDF').click();
	const download = page.getByRole('link', { name: 'Download PDF' });
	await expect(download).toHaveAttribute('href', /^blob:/);
	const url = await download.getAttribute('href');
	await expect(page.getByTitle('Visit PDF preview')).toHaveAttribute('src', url!);
	expect(requests.map((r) => new URL(r).search)).toEqual(
		Array(2).fill('?from=2026-03-01&to=2026-03-31&pressure=true')
	);
	const pending = page.waitForEvent('download');
	await download.click();
	const file = await pending;
	const pdf = await PDFDocument.load(await readFile(await file.path()));
	expect(pdf.getPageCount()).toBe(1);
	expect(pdf.getPage(0).getSize()).toEqual({ width: PageSizes.A4[0], height: PageSizes.A4[1] });
	const changes = page.getByText('Changes in results');
	await expect(changes).toBeVisible();
	await page.getByLabel(/Żelazo 15.5/).uncheck();
	await expect(download).toHaveCount(0);
	await expect(changes).toHaveCount(0);
	await page.getByLabel('Question 2').fill('Pytanie '.repeat(700));
	await page.getByText('Preview PDF').click();
	await expect(page.getByRole('alert').first()).toContainText('exceeds one A4 page');
	await expect(download).toHaveCount(0);
});

test('refuses to render stale records after access is lost', async ({ page }) => {
	let allowed = true;
	await page.route('**/api/visit-summary?*', (route) =>
		route.fulfill(
			allowed
				? { json: { results: [result], events: [], orders: [], pressure: null } }
				: { status: 403, json: { detail: 'Access denied' } }
		)
	);
	expect((await page.goto('/visit'))?.status()).toBe(200);
	await page.getByText('Load records').click();
	await expect(page.getByText(/Żelazo/)).toBeVisible();
	allowed = false;
	await page.getByText('Preview PDF').click();
	await expect(page.getByRole('alert').first()).toContainText('Access denied');
	await expect(page.getByText(/Żelazo|Download PDF/)).toHaveCount(0);
});

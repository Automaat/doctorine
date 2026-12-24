import { expect, test, type APIRequestContext } from '@playwright/test';
import type { TreatmentEvent } from '../src/lib/types';

const path = '/api/treatment-events';
const initial = {
	name: 'Synthetic timeline',
	kind: 'start',
	effective_on: '2024-02-29',
	instructions: 'Recorded text'
};

async function create(request: APIRequestContext, fields: Partial<TreatmentEvent>) {
	const response = await request.post(path, { data: { ...initial, ...fields } });
	expect(response.status()).toBe(201);
	return (await response.json()) as TreatmentEvent;
}

test('selects current events in effective order and preserves concurrent corrections', async ({
	request
}) => {
	const stop = await create(request, { kind: 'stop', effective_on: null });
	const change = await create(request, { kind: 'change', effective_on: '2024-03-15' });
	const start = await create(request, {});
	const query = `${path}?id=${change.id}&id=${stop.id}&id=${start.id}`;
	expect(await (await request.get(query)).json()).toEqual([start, change, stop]);
	const correction = `${path}/${start.id}/corrections`;
	const edits = await Promise.all(
		['First edit', 'Second edit'].map((instructions) =>
			request.post(correction, {
				data: {
					...initial,
					revision: 1,
					effective_on: '2024-03-16',
					document_id: null,
					instructions
				}
			})
		)
	);
	expect(edits.map((r) => r.status()).sort()).toEqual([201, 409]);
	const corrected = await edits.find((r) => r.status() === 201)?.json();
	expect(corrected).toMatchObject({ id: start.id, revision: 2, effective_on: '2024-03-16' });
	expect(await (await request.get(`${path}/${start.id}/revisions`)).json()).toEqual([
		start,
		corrected
	]);
	expect(await (await request.get(query)).json()).toEqual([change, corrected, stop]);
	expect(await (await request.get(query + '&to=2024-02-29')).json()).toEqual([]);
	expect(await (await request.get(query + '&from=2024-03-15&to=2024-03-16')).json()).toEqual([
		change,
		corrected
	]);
	expect(
		(await request.post(correction, { data: { ...initial, document_id: null } })).status()
	).toBe(422);
	expect(
		(await request.post(path, { data: { ...initial, effective_on: '2023-02-29' } })).status()
	).toBe(422);
	expect(
		(await request.post(path, { data: { ...initial, document_id: 2147483647 } })).status()
	).toBe(422);
});

test('requires explicit null to clear a date or document in a correction', async ({ request }) => {
	const fields = { name: initial.name, kind: initial.kind, instructions: 'Corrected text' };
	expect((await request.post(path, { data: fields })).status()).toBe(422);
	const event = await create(request, {});
	const correction = `${path}/${event.id}/corrections`;
	const edit = { ...fields, revision: event.revision };
	const incomplete = [edit, { ...edit, effective_on: null }, { ...edit, document_id: null }];
	const results = await Promise.all(incomplete.map((data) => request.post(correction, { data })));
	expect(results.map((result) => result.status())).toEqual([422, 422, 422]);
	expect(await (await request.get(`${path}/${event.id}/revisions`)).json()).toEqual([event]);
	const cleared = await request.post(correction, {
		data: { ...edit, effective_on: null, document_id: null }
	});
	expect(cleared.status()).toBe(201);
	expect(await cleared.json()).toMatchObject({
		revision: 2,
		effective_on: null,
		document_id: null
	});
});

test('rejects anonymous access and read-only writes', async ({ playwright, request, baseURL }) => {
	const guest = await playwright.request.newContext({
		baseURL,
		storageState: { cookies: [], origins: [] }
	});
	const auth = await request.post('/api/tokens', {
		data: { name: 'Synthetic read access', scope: 'read' }
	});
	const { id, token } = await auth.json();
	try {
		const headers = { authorization: `Bearer ${token}` };
		expect((await guest.get(path)).status()).toBe(401);
		expect((await guest.get(`${path}/1/revisions`)).status()).toBe(401);
		expect((await guest.get(path, { headers })).status()).toBe(200);
		await Promise.all(
			[path, `${path}/1/corrections`].map(async (url) => {
				expect((await guest.post(url, { data: initial })).status()).toBe(401);
				expect((await guest.post(url, { headers, data: initial })).status()).toBe(403);
			})
		);
	} finally {
		await guest.dispose();
		await request.delete(`/api/tokens/${id}`);
	}
});

test('links a document without changing supplements or deleting history with the file', async ({
	request,
	page,
	baseURL
}) => {
	const supplement = { name: 'Synthetic supplement', value: 'as recorded', frequency: 'weekly' };
	const existing = await (await request.post('/api/supplements', { data: supplement })).json();
	const upload = await request.post('/api/documents', {
		headers: { Origin: new URL(baseURL!).origin },
		multipart: {
			title: 'Synthetic instructions',
			file: {
				name: 'synthetic.pdf',
				mimeType: 'application/pdf',
				buffer: Buffer.from('%PDF-1.4\n%%EOF')
			}
		}
	});
	expect(upload.status()).toBe(201);
	const document = await upload.json();
	const event = await create(request, {
		name: `Linked event ${document.id}`,
		kind: 'change',
		document_id: document.id
	});
	expect(event.document_id).toBe(document.id);
	const missingLink = await request.post(`${path}/${event.id}/corrections`, {
		data: { ...initial, revision: event.revision }
	});
	expect(missingLink.status()).toBe(422);
	expect(await (await request.get(`${path}?id=${event.id}`)).json()).toEqual([event]);
	await page.goto('/treatments');
	const row = page
		.getByRole('listitem')
		.filter({ has: page.getByRole('heading', { name: event.name, exact: true }) });
	await expect(row.getByRole('link')).toHaveAttribute(
		'href',
		`/api/documents/${document.id}/download`
	);
	await row.getByRole('button', { name: `Options · ${event.name}, 29 Feb 2024` }).click();
	await row.getByRole('menuitem', { name: 'Correct event' }).click();
	const form = page.getByRole('dialog', { name: 'Correct event' });
	await expect(form.getByRole('radio', { name: 'Change' })).toBeChecked();
	await expect(form.getByLabel('Linked document')).toBeVisible();
	await expect(form.getByLabel('Linked document')).toHaveValue(String(document.id));
	await expect(form.getByLabel('Effective date')).toHaveValue(initial.effective_on);
	await form.getByLabel('Recorded instructions').fill('Edited instructions');
	await form.getByRole('button', { name: 'Save correction' }).click();
	await expect(form).toBeHidden();
	await expect(row).toContainText('Edited instructions');
	await expect(row.locator('summary', { hasText: 'Earlier versions' })).toBeVisible();
	await expect(row.getByRole('link')).toHaveAttribute(
		'href',
		`/api/documents/${document.id}/download`
	);
	expect((await request.delete(`/api/documents/${document.id}`)).status()).toBe(204);
	expect(await (await request.get(`${path}?id=${event.id}`)).json()).toEqual([
		expect.objectContaining({
			id: event.id,
			kind: 'change',
			revision: 2,
			instructions: 'Edited instructions',
			document_id: null
		})
	]);
	expect(await (await request.get('/api/supplements')).json()).toContainEqual(existing);
});

test('records an unknown date, corrects it, and selects events on mobile', async ({
	page,
	request
}) => {
	const name = `Manual entry ${Date.now()}`;
	await create(request, { name, kind: 'stop', effective_on: '2024-03-01' });
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/supplements');
	await page.getByRole('link', { name: 'Treatment history' }).click();
	await page.getByRole('button', { name: 'Add event' }).click();
	const added = page.getByRole('dialog', { name: 'New event' });
	await added.getByLabel('Treatment name').fill(name);
	await added.getByLabel('Date unknown', { exact: true }).check();
	await added.getByLabel('Recorded instructions').fill('Original note');
	await added.getByRole('button', { name: 'Save event' }).click();
	await expect(added).toBeHidden();
	const item = page.locator('li').filter({ hasText: name }).filter({ hasText: 'Original note' });
	await expect(item).toContainText('Date unknown');
	await item.getByRole('button', { name: `Options · ${name}, Date unknown` }).click();
	await item.getByRole('menuitem', { name: 'Correct event' }).click();
	const corrected = page.getByRole('dialog', { name: 'Correct event' });
	const unknown = corrected.getByLabel('Date unknown', { exact: true });
	await expect(unknown).toBeChecked();
	await unknown.uncheck();
	await corrected.getByLabel('Effective date').fill('2024-02-29');
	await corrected.getByLabel('Recorded instructions').fill('Corrected note');
	await corrected.getByRole('button', { name: 'Save correction' }).click();
	await expect(corrected).toBeHidden();
	await page.getByRole('button', { name: 'Select events' }).click();
	await page.getByRole('checkbox', { name: `Select ${name}, Start, 29 Feb 2024` }).check();
	await page.getByRole('checkbox', { name: `Select ${name}, Stop, 1 Mar 2024` }).check();
	await page.getByRole('button', { name: 'Show selected (2)' }).click();
	const rows = page.locator('li[id^="event-"]');
	await expect(rows).toHaveCount(2);
	await expect(rows.first()).toContainText('1 Mar 2024');
	await expect(rows.last()).toContainText('29 Feb 2024');
	await expect(rows.last()).toContainText('Corrected note');
	await expect(page.getByText('Original note')).toHaveCount(0);
	await rows.last().locator('summary', { hasText: 'Earlier versions' }).click();
	await expect(page.getByText('Original note')).toBeVisible();
	await page.getByRole('button', { name: 'Show all' }).click();
	await expect(rows.filter({ hasText: name })).toHaveCount(2);
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
});

// @vitest-environment-options {"url":"https://doctorine.test"}
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import Nutrition from './Nutrition.svelte';
import { previewServings, replacement, type Saved } from './nutrition';

const day = '2026-03-29';
const offset = -new Date(2026, 2, 29).getTimezoneOffset() || 0;
const columns =
	'Day,Group,Food Name,Amount,Energy (kcal),Protein (g),Iron (mg),Calcium (mg),Vitamin D (IU),Category';
const serving =
	day + ',private group,"Example, ""quoted""\nlabel",0.5 cup,20.25,1.00025,0.0004,0,10,Snacks';
const sample = [
	columns,
	serving,
	serving,
	day + ',x,sample,1,123,12,10,10,10,Supplements',
	day + ',x,sample,1,123,12,10,10,10,Unknown',
	'2026-03-28,x,sample,1,123,12,10,10,10,Snacks',
	'2026-03-30,x,sample,1,123,12,10,10,10,Snacks'
].join('\r\n');
const totals = {
	family: 'nutrition',
	day,
	revision: 1,
	offset_minutes: offset,
	coverage: 'partial',
	values: { energy_kcal: 41, protein_mg: 2001, iron_ug: 1, calcium_mg: 0, vitamin_d_ug: 1 }
} as const;

it('sums only local-day food servings before rounding once and excludes raw fields', () => {
	const preview = previewServings('\uFEFF' + sample, day);
	expect(preview).toMatchObject({ count: 2, supplements: 1, excluded: 1, missing: {} });
	expect(replacement(preview)).toEqual(totals);
	expect(JSON.stringify(preview)).not.toMatch(/private|quoted|sample|cup|Snacks/);
});

it('replays a duplicate export as a no-op and replaces corrected servings without summing versions', () => {
	expect(replacement(previewServings(sample, day), totals)).toBeUndefined();
	const corrected = previewServings(columns + '\n' + serving, day);
	expect(replacement(corrected, totals)).toEqual({
		...totals,
		revision: 2,
		values: { energy_kcal: 20, protein_mg: 1000, calcium_mg: 0 }
	});
	expect(corrected.missing).toEqual({
		iron_ug: 'Below rounding threshold',
		vitamin_d_ug: 'Below rounding threshold'
	});
	expect(
		replacement(corrected, { family: 'nutrition', day, revision: 2, withdrawn: true })
	).toBeUndefined();
});

it('keeps zeroes while omitting unsupported, incomplete, out-of-range and malformed fields', () => {
	const csv = [
		columns.replace('kcal', 'kJ'),
		serving,
		day + ',x,sample,1,12,,1.0000001,0,500000,Snacks'
	].join('\n');
	expect(previewServings(csv, day)).toMatchObject({
		values: { calcium_mg: 0 },
		missing: {
			energy_kcal: 'Unsupported unit',
			protein_mg: 'Missing serving value',
			iron_ug: 'Invalid quantity',
			vitamin_d_ug: 'Outside sync range'
		}
	});
});

it('omits unavailable days, supplement-only days and exports without nutrient columns', () => {
	for (const text of [
		columns,
		sample.replaceAll('Snacks', 'Supplements'),
		'Day,Food Name,Amount,Category\n' + day + ',example,1,Snacks'
	]) {
		expect(replacement(previewServings(text, day))).toBeUndefined();
	}
});

it.each([
	columns + ',Day',
	columns + '\n' + day + ',"bad',
	columns + '\n' + day + ',short',
	'Date,Group,Energy (kcal)'
])('rejects ambiguous files without echoing content', (csv) => {
	expect(() => previewServings(csv, day)).toThrow(/Invalid servings|Expected Cronometer/);
});

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));
const upload = vi.fn<typeof fetch>();
const grant = { source: 'device', purpose: 'nutrition', revision: 3, granted: true };
const props = { account: 7, day, consents: [grant] };
const key = 'dsync_' + 'x'.repeat(43);
let rows: Saved[];
let owner: number;
let revision: number;
beforeEach(stubDialogs);
beforeEach(() => {
	owner = 7;
	rows = [];
	revision = 3;
	vi.stubGlobal('fetch', upload);
	vi.mocked(api.get).mockImplementation(async (path, options) => {
		if (path === '/api/auth/me') return { id: owner };
		if (path === '/api/consents') return [{ ...grant, revision }];
		if (path === '/api/sync/aggregates') {
			if (options?.query?.account_id !== owner) throw new Error('409');
			return rows;
		}
		throw new Error('Unexpected request');
	});
});
afterEach(() => {
	cleanup();
	document.documentElement.lang = 'en';
	vi.unstubAllGlobals();
	vi.resetAllMocks();
});

async function show() {
	await fireEvent.click(await screen.findByRole('button', { name: 'Show dietary totals' }));
}

async function select(text = sample) {
	const input = await screen.findByLabelText(/Preview servings/);
	await fireEvent.change(input, {
		target: { files: [{ size: text.length, text: async () => text }] }
	});
}
async function authorize(position = 4) {
	await fireEvent.click(await screen.findByRole('button', { name: 'Review import' }));
	await fireEvent.input(await screen.findByLabelText('Device key'), { target: { value: key } });
	await fireEvent.input(screen.getByLabelText('Device position'), {
		target: { value: String(position) }
	});
	await fireEvent.click(screen.getByRole('button', { name: /^(Save|Replace) dietary totals/ }));
}

it('previews locally, sends only the allowed aggregate and suppresses duplicate uploads', async () => {
	upload.mockResolvedValue(Response.json({ cursor: 5 }));
	render(Nutrition, props);
	expect(api.get).not.toHaveBeenCalled();
	await show();
	await select();
	await screen.findByText(/2 food servings/);
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/sync/aggregates', {
		query: { account_id: 7, family: 'nutrition', from: day, to: day },
		signal: expect.any(AbortSignal)
	});
	expect(upload).not.toHaveBeenCalled();
	await authorize();
	await screen.findByText(/Next device position 5/);
	expect(upload).toHaveBeenCalledExactlyOnceWith(
		'/api/sync/v1',
		expect.objectContaining({
			method: 'POST',
			credentials: 'omit',
			redirect: 'error',
			headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key },
			body: JSON.stringify({ account_id: 7, cursor: 4, aggregates: [totals] })
		})
	);
	await select();
	await screen.findByText(/Already saved/);
	expect(screen.queryByRole('button', { name: 'Review import' })).toBeNull();
	expect(upload).toHaveBeenCalledTimes(1);
});
it('keeps the key input and upload unavailable over HTTP', async () => {
	vi.stubGlobal('location', new URL('http://doctorine.test'));
	render(Nutrition, props);
	await show();
	await select();
	await screen.findByText(/Open Doctorine over HTTPS/);
	expect(screen.queryByRole('button', { name: 'Review import' })).toBeNull();
	expect(screen.queryByLabelText('Device key')).toBeNull();
	expect(upload).not.toHaveBeenCalled();
});

it('requires explicit replacement and stops on a conflicting writer', async () => {
	rows = [totals];
	upload.mockResolvedValue(new Response(null, { status: 409 }));
	render(Nutrition, props);
	await show();
	await select(columns + '\n' + serving);
	await screen.findByText(/Replacing the day/);
	await authorize();
	await screen.findByText(/Import unconfirmed/);
	expect(upload).toHaveBeenCalledTimes(1);
	expect(JSON.parse(String(upload.mock.calls[0][1]?.body))).toEqual({
		account_id: 7,
		cursor: 4,
		aggregates: [
			{ ...totals, revision: 2, values: { energy_kcal: 20, protein_mg: 1000, calcium_mg: 0 } }
		]
	});
	expect(screen.queryByLabelText('Device key')).toBeNull();
	expect(screen.queryByLabelText(/Preview servings/)).toBeNull();
	expect(screen.queryByText('41 kcal')).toBeNull();
});

it.each(['interrupted', 'truncated', 'wrong cursor'])(
	'reconciles a saved day without resending when the receipt fails (%s)',
	async (failure) => {
		if (failure === 'interrupted') upload.mockRejectedValueOnce(new TypeError('Disconnected'));
		else if (failure === 'truncated') upload.mockResolvedValueOnce(new Response('{"cursor":'));
		else upload.mockResolvedValueOnce(Response.json({ cursor: 4 }));

		const view = render(Nutrition, props);
		await show();
		await select();
		await authorize();
		await screen.findByText(/Import unconfirmed/);
		expect(screen.queryByText(/Next device position/)).toBeNull();
		expect(screen.queryByLabelText('Device key')).toBeNull();
		expect(screen.queryByLabelText(/Preview servings/)).toBeNull();

		view.unmount();
		rows = [totals];
		render(Nutrition, props);
		await show();
		await screen.findByText('41 kcal');
		await select();
		await screen.findByText(/Already saved/);
		expect(upload).toHaveBeenCalledTimes(1);
	}
);

it('never promotes a rejected correction to the original after a guessed position', async () => {
	const edit = columns + '\n' + serving;
	upload
		.mockRejectedValueOnce(new TypeError('Disconnected'))
		.mockResolvedValueOnce(new Response(null, { status: 409 }))
		.mockResolvedValueOnce(Response.json({ cursor: 5 }));
	render(Nutrition, props);
	await show();
	await select(sample);
	await authorize();
	await screen.findByText(/Import unconfirmed/);
	await show();
	await select(edit);
	await authorize(5);
	await screen.findByText(/Keep the original and corrected files separate/);
	await show();
	await screen.findByText('No dietary totals saved.');
	expect(upload).toHaveBeenCalledTimes(2);
	expect(screen.queryByText(/Next device position|20 kcal|41 kcal/)).toBeNull();
	await select(sample);
	await authorize();
	await screen.findByText(/Next device position 5/);
	const requests = upload.mock.calls.map(([, options]) => JSON.parse(String(options?.body)));
	expect(requests[0]).toEqual({ account_id: 7, cursor: 4, aggregates: [totals] });
	expect(requests[1].cursor).toBe(5);
	expect(requests[1].aggregates[0].values.energy_kcal).toBe(20);
	expect(requests[2]).toEqual(requests[0]);
});

it('discards a late receipt after revocation and never transfers it to a new grant', async () => {
	const pending = Promise.withResolvers<Response>();
	upload.mockReturnValueOnce(pending.promise);
	const view = render(Nutrition, props);
	await show();
	await select();
	await authorize();
	await vi.waitFor(() => expect(upload).toHaveBeenCalledTimes(1));
	const signal = upload.mock.calls[0][1]?.signal;
	await view.rerender({ ...props, consents: [{ ...grant, granted: false, revision: 4 }] });
	await screen.findByText(/Consent is off/);
	expect(signal?.aborted).toBe(true);
	pending.resolve(Response.json({ cursor: 5 }));
	revision = 5;
	await view.rerender({ ...props, consents: [{ ...grant, revision }] });
	await show();
	await screen.findByLabelText(/Preview servings/);
	expect(screen.queryByText(/Next device position|41 kcal|food servings/)).toBeNull();
	expect(screen.queryByLabelText('Device key')).toBeNull();
	expect(upload).toHaveBeenCalledTimes(1);
});

it.each([401, 403])(
	'clears denied access on %i and never retries automatically',
	async (status) => {
		upload.mockResolvedValue(new Response(null, { status }));
		rows = [totals];
		render(Nutrition, props);
		await show();
		await select(columns + '\n' + serving);
		await authorize();
		await screen.findByText(/Access denied/);
		expect(screen.queryByText(/food servings|41 kcal/)).toBeNull();
		expect(screen.queryByLabelText(/Preview servings|Device key|Device position/)).toBeNull();
		expect(upload).toHaveBeenCalledTimes(1);
	}
);
it.each(['account', 'consent'])('rechecks the %s before upload', async (change) => {
	render(Nutrition, props);
	await show();
	await select();
	if (change === 'account') owner = 8;
	else revision = 5;
	await authorize();
	await screen.findByText(/Import unconfirmed/);
	expect(upload).not.toHaveBeenCalled();
});
it('requires current nutrition consent even with pressure enabled at the same revision', async () => {
	render(Nutrition, props);
	await show();
	await select();
	vi.mocked(api.get)
		.mockResolvedValueOnce({ id: owner })
		.mockResolvedValueOnce([
			{ ...grant, granted: false, revision: 4 },
			{ ...grant, purpose: 'pressure' }
		]);
	await authorize();
	await screen.findByText(/Import unconfirmed/);
	expect(screen.queryByLabelText('Device key')).toBeNull();
	expect(upload).not.toHaveBeenCalled();
});
it('retains existing totals after revocation and prevents local selection', async () => {
	rows = [totals];
	render(Nutrition, { ...props, consents: [{ ...grant, granted: false }] });
	await show();
	await screen.findByText('41 kcal');
	expect(screen.queryByLabelText(/Preview servings/)).toBeNull();
	expect(upload).not.toHaveBeenCalled();
});
it('does not expose another account’s saved day', async () => {
	rows = [totals];
	owner = 8;
	render(Nutrition, props);
	await show();
	await screen.findByText(/Dietary totals unavailable/);
	expect(screen.queryByText('41 kcal')).toBeNull();
	expect(api.get).toHaveBeenCalledTimes(1);
	expect(screen.queryByLabelText(/Preview servings/)).toBeNull();
});

it.each(['account', 'day', 'consent'])('ignores a late read after a %s change', async (change) => {
	const pending = Promise.withResolvers<Saved[]>();
	vi.mocked(api.get).mockReturnValueOnce(pending.promise);
	const view = render(Nutrition, props);
	await show();
	await tick();
	const signal = vi.mocked(api.get).mock.calls[0][1]?.signal;
	const next = {
		account: change === 'account' ? 8 : props.account,
		day: change === 'day' ? '2026-03-30' : day,
		consents: change === 'consent' ? [{ ...grant, granted: false, revision: 4 }] : [grant]
	};
	owner = next.account;
	await view.rerender(next);
	await show();
	await screen.findByText('No dietary totals saved.');
	expect(signal?.aborted).toBe(true);
	expect(api.get).toHaveBeenLastCalledWith('/api/sync/aggregates', {
		query: { account_id: next.account, family: 'nutrition', from: next.day, to: next.day },
		signal: expect.any(AbortSignal)
	});
	pending.resolve([totals]);
	await tick();
	expect(screen.queryByText(/41 kcal|Dietary totals unavailable/)).toBeNull();
	expect(screen.getByText('No dietary totals saved.')).toBeTruthy();
	expect(upload).not.toHaveBeenCalled();
});

it.each(['mismatch', 'error'])('clears saved totals and preview on a read %s', async (failure) => {
	rows = [totals];
	const view = render(Nutrition, props);
	await show();
	await screen.findByText('41 kcal');
	await select(columns + '\n' + serving);
	await screen.findByText('20 kcal');
	if (failure === 'error') vi.mocked(api.get).mockRejectedValueOnce(new Error('Unavailable'));
	await view.rerender({ ...props, day: '2026-03-30' });
	await show();
	await screen.findByText(/Dietary totals unavailable/);
	expect(screen.queryByText(/41 kcal|20 kcal|food servings/)).toBeNull();
	expect(screen.queryByLabelText(/Preview servings|Device key/)).toBeNull();
	expect(upload).not.toHaveBeenCalled();
});
it('discards an in-flight local read on day change', async () => {
	const view = render(Nutrition, props);
	await show();
	const input = await screen.findByLabelText(/Preview servings/);
	const pending = Promise.withResolvers<string>();
	await fireEvent.change(input, {
		target: { files: [{ size: 100, text: () => pending.promise }] }
	});
	await view.rerender({ ...props, day: '2026-03-30' });
	await show();
	pending.resolve(sample);
	await screen.findByLabelText(/Preview servings · 30 Mar 2026/);
	expect(screen.queryByText(/food servings/)).toBeNull();
});

it('shows Polish quantities, omitted fields and zeroes without uploading a preview', async () => {
	document.documentElement.lang = 'pl';
	render(Nutrition, props);
	expect(api.get).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByRole('button', { name: 'Pokaż dane o diecie' }));
	const input = await screen.findByLabelText(/Podgląd porcji · 29 mar 2026/);
	const text =
		columns.replace('Energy (kcal)', 'Energy (kJ)') + '\n' + serving.replace('1.00025', '12.345');
	await fireEvent.change(input, {
		target: { files: [{ size: text.length, text: async () => text }] }
	});
	await screen.findByText(/1 porcja żywności/);
	screen.getByText('Białko');
	screen.getByText('12 345 mg');
	screen.getByText('0 mg');
	screen.getByText('Nieobsługiwana jednostka');
	expect(screen.getAllByText('Poniżej progu zaokrąglenia')).toHaveLength(2);
	expect(screen.queryByText(/2026-03-29|Unsupported unit|Below rounding threshold/)).toBeNull();
	await fireEvent.click(screen.getByRole('button', { name: 'Przejdź do zapisu' }));
	await screen.findByLabelText('Klucz urządzenia');
	screen.getByLabelText('Pozycja urządzenia');
	await fireEvent.click(screen.getByRole('button', { name: 'Anuluj' }));
	expect(upload).not.toHaveBeenCalled();
});

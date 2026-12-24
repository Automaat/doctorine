import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { importReading } from '../../../scripts/reading';
import Reading from './Reading.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

const day = '2026-01-02';
const grant = { source: 'device', purpose: 'reading', granted: true, revision: 3 };
const panel = { account: 1, day, consents: [grant] };
const show = (name = 'Show reading time') => fireEvent.click(screen.getByRole('button', { name }));
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
const timed = {
	family: 'reading',
	day,
	revision: 1,
	coverage: 'partial',
	values: { reading_seconds: 91, sessions: 1 }
};
const range = ['--from', '2026-01-01', '--to', '2026-01-03'];
const zone = ['--zone', 'UTC'];
const key = () => 'dsync_' + 'X'.repeat(43);
const readState = () => JSON.parse(readFileSync(join(dir, 'reading.json'), 'utf8'));
const request = vi.fn<typeof fetch>();
let dir: string;
let file: string;
let pairing: string[];

function timers(path: string, lines: string) {
	writeFileSync(path, 'start_time,duration\n' + lines);
}

beforeEach(() => {
	vi.stubGlobal('fetch', request);
	dir = mkdtempSync(join(tmpdir(), 'reading-test-'));
	file = join(dir, 'private.csv');
	timers(file, '1767311940,120\n1767312200,40\n');
	pairing = [
		...zone,
		'--state',
		dir,
		'--account',
		'1',
		'--client',
		'2',
		'--consent',
		'3',
		'--origin',
		'https://example.invalid'
	];
});
afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	request.mockReset();
	rmSync(dir, { recursive: true, force: true });
});

it('previews merged KOReader timers, syncs only daily values, replays with no changes and renders the journal', async () => {
	const other = join(dir, 'other.csv');
	timers(other, '1767312000,90\n1767312200,40\n1767312400,0\n1767312450,\nprivate annotation\n');
	const input = [...range, file, other];
	const preview = await importReading([...zone, ...input]);
	expect(preview).toMatchObject({
		source: 'KOReader timers',
		skipped: 3,
		changes: 2,
		readingDays: 2,
		unavailableDays: 1
	});
	expect(JSON.stringify(preview)).not.toContain('private');
	expect(request).not.toHaveBeenCalled();

	request.mockResolvedValueOnce(Response.json({ cursor: 1 }));
	const apply = [...pairing, '--apply', ...input];
	expect(await importReading(apply, key)).toMatchObject({ uploaded: 2 });
	const [url, options] = request.mock.calls[0];
	expect(url).toBe('https://example.invalid/api/sync/v1');
	expect(options).toMatchObject({ method: 'POST', credentials: 'omit', redirect: 'error' });
	const batch = JSON.parse(String(options?.body));
	const common = { family: 'reading', coverage: 'partial', offset_minutes: 0, revision: 1 };
	expect(batch).toEqual({
		account_id: 1,
		cursor: 0,
		aggregates: [
			{ ...common, day: '2026-01-01', values: { reading_seconds: 60, sessions: 1 } },
			{ ...common, day, values: { reading_seconds: 130, sessions: 2 } }
		]
	});
	expect(await importReading(apply, key)).toMatchObject({ changes: 0 });
	expect(request).toHaveBeenCalledTimes(1);
	const saved = readFileSync(join(dir, 'reading.json'), 'utf8');
	expect(saved).not.toContain(key());
	expect(saved).not.toContain('private');

	request.mockResolvedValueOnce(Response.json(batch.aggregates));
	render(Reading, panel);
	expect(request).toHaveBeenCalledTimes(1);
	await show();
	await screen.findByText('2 min 10 s');
	expect(fact('Sessions')).toBe('2');
	screen.getByText('Only part of the day was recorded');
	screen.getByText(/Days with timed reading · 2 of 7/);
	screen.getByText(/Without recorded duration · 5 days/);
	const details = screen.getByText('Source and details');
	expect(details.closest('details')?.open).toBe(false);
	await fireEvent.click(details);
	screen.getByText(/Paired device · 2 Jan 2026 · Version 1/);
	screen.getByText(/Partial time records · 2 days/);
	expect(request.mock.calls[1][0]).toBe(
		'/api/sync/aggregates?family=reading&from=2025-12-27&to=2026-01-02&account_id=1'
	);
});

it('requires explicit corrections and retains days missing from a newer export', async () => {
	request
		.mockResolvedValueOnce(Response.json({ cursor: 1 }))
		.mockResolvedValueOnce(Response.json({ cursor: 2 }));
	const args = [...pairing, ...range, file];
	await importReading([...args, '--apply'], key);
	timers(file, '1767312200,80');
	expect(await importReading(args, key)).toMatchObject({ changes: 1, replacements: 1 });
	await expect(importReading([...args, '--apply'], key)).rejects.toThrow(/replace/);
	expect(request).toHaveBeenCalledTimes(1);
	await importReading([...args, '--apply', '--replace'], key);
	const next = JSON.parse(String(request.mock.calls[1][1]?.body));
	expect(next.cursor).toBe(1);
	expect(next.aggregates).toMatchObject([
		{ day, revision: 2, values: { reading_seconds: 80, sessions: 1 } }
	]);
	timers(file, '1767311940,60');
	expect(await importReading(args, key)).toMatchObject({ changes: 0 });
});

it('holds the original request across lost receipts and refuses another pairing', async () => {
	request
		.mockRejectedValueOnce(new Error('offline'))
		.mockResolvedValueOnce(Response.json({ cursor: 1 }));
	const apply = [...pairing, ...range, '--apply', file];
	await expect(importReading(apply, key)).rejects.toThrow();
	const retry = [...pairing, '--retry', '--apply'];
	await Promise.all(
		['--account', '--client', '--consent', '--origin', '--zone'].map(async (opt) => {
			const changed = [...retry];
			changed[changed.indexOf(opt) + 1] = opt === '--origin' ? 'https://other.invalid' : '5';
			await expect(importReading(changed, key)).rejects.toThrow(/Pairing changed/);
		})
	);
	await expect(importReading(retry, () => 'dsync_' + 'Y'.repeat(43))).rejects.toThrow(
		/Pairing changed/
	);
	await expect(importReading(apply, key)).rejects.toThrow(/Pending/);
	rmSync(file);
	expect(await importReading(retry, key)).toEqual({ uploaded: 2, cursor: 1 });
	expect(request).toHaveBeenCalledTimes(2);
	expect(request.mock.calls[1][1]?.body).toBe(request.mock.calls[0][1]?.body);
});

it.each([401, 403, 409])('pauses rejected batches on %i and refuses replay', async (status) => {
	request.mockResolvedValueOnce(new Response(null, { status }));
	await expect(importReading([...pairing, '--apply', ...range, file], key)).rejects.toThrow(
		/paused/
	);
	await expect(importReading([...pairing, '--apply', '--retry'], key)).rejects.toThrow(/paused/);
	if (status !== 409) {
		await expect(
			importReading(
				[...pairing, '--apply', '--select-cursor', '0', '--retry-day', day, '--confirm-unsaved'],
				key
			)
		).rejects.toThrow(/paused/);
		const archive = [...pairing, '--apply', '--conflict-day', day, '--archive-conflict-at'];
		await expect(importReading([...archive, '0'], key)).rejects.toThrow(/409/);
		await expect(importReading([...archive, '1', '--ack-day', '2026-01-01'], key)).rejects.toThrow(
			/409/
		);
		await expect(importReading([...pairing, '--apply', ...range, file], key)).rejects.toThrow(
			/paused/
		);
	}
	expect(request).toHaveBeenCalledTimes(1);
});

it.each([1, 2])(
	'reconciles a mixed 409 at cursor %i and holds later edits across restarts',
	async (cursor) => {
		const disputed = '2026-01-01';
		const apply = [...pairing, '--apply'];
		const replace = [...apply, '--replace', ...range, file];
		request.mockResolvedValueOnce(Response.json({ cursor: 1 }));
		await importReading([...apply, ...range, file], key);
		timers(file, '1767311940,30\n1767312200,80');
		if (cursor === 2) {
			request.mockRejectedValueOnce(new Error('lost receipt'));
			await expect(importReading(replace, key)).rejects.toThrow(/lost receipt/);
		}
		request.mockResolvedValueOnce(new Response(null, { status: 409 }));
		const attempt = cursor === 1 ? replace : [...apply, '--retry'];
		await expect(importReading(attempt, key)).rejects.toThrow(/paused/);
		const rejected = readState();
		expect(rejected).toMatchObject({ cursor: 1, rejection: 409 });
		const archive = [...apply, '--conflict-day', disputed, '--archive-conflict-at'];
		await expect(importReading([...archive, '0'], key)).rejects.toThrow(/cursor/);
		await expect(importReading([...archive, '3'], key)).rejects.toThrow(/cursor/);
		await expect(importReading([...archive, '2'], key)).rejects.toThrow(/accepted day/);
		await expect(importReading([...archive, '1', '--ack-day', day], key)).rejects.toThrow(
			/accepted day/
		);
		await expect(
			importReading([...archive, '1', '--conflict-day', day + '0'], key)
		).rejects.toThrow(/disputed/);
		expect(readState()).toEqual(rejected);
		const ack = cursor === 2 ? ['--ack-day', day] : [];
		expect(await importReading([...archive, String(cursor), ...ack], key)).toEqual({
			archived: 1,
			cursor: 1,
			selectedCursor: cursor,
			pending: cursor === 1 ? 1 : 0,
			provisional: ack.length ? 1 : 0
		});
		expect(readState().saved).toEqual(rejected.saved);
		expect(request).toHaveBeenCalledTimes(cursor + 1);
		if (cursor === 1) {
			request.mockResolvedValueOnce(Response.json({ cursor: 2 }));
			await importReading([...apply, '--retry'], key);
			expect(JSON.parse(String(request.mock.calls[2][1]?.body))).toEqual({
				account_id: 1,
				cursor: 1,
				aggregates: [rejected.pending[1]]
			});
		}
		expect(await importReading(replace, key)).toMatchObject({ changes: 0, heldDays: [disputed] });
		timers(file, '1767311940,40\n1767312200,80\n1767398400,20');
		request.mockResolvedValueOnce(Response.json({ cursor: 3 }));
		expect(await importReading(replace, key)).toMatchObject({ uploaded: 1, heldDays: [disputed] });
		expect(JSON.parse(String(request.mock.calls[3][1]?.body))).toMatchObject({
			cursor: 2,
			aggregates: [{ day: '2026-01-03', revision: 1 }]
		});
		expect(await importReading(replace, key)).toMatchObject({ changes: 0, heldDays: [disputed] });
		timers(file, '1767311940,30');
		expect(await importReading(replace, key)).toMatchObject({
			changes: 0,
			totals: [],
			heldDays: [disputed]
		});
		expect(request).toHaveBeenCalledTimes(4);
		expect(readState().saved[day]).toEqual(rejected.pending[1]);
		expect(readState().choice).toBeUndefined();
		expect(readState()).toMatchObject({
			cursor: 3,
			conflicts: { [disputed]: rejected.pending[0] },
			localEdits: { [disputed]: { revision: 2, values: { reading_seconds: 40 } } }
		});
	}
);

it('reverses a mistaken next cursor after restart without losing an unaffected replacement', async () => {
	const apply = [...pairing, '--apply'];
	const first = '2026-01-01';
	request.mockResolvedValueOnce(Response.json({ cursor: 1 }));
	await importReading([...apply, ...range, file], key);
	timers(file, '1767311940,30\n1767312200,80');
	request.mockResolvedValueOnce(new Response(null, { status: 409 }));
	await expect(importReading([...apply, '--replace', ...range, file], key)).rejects.toThrow(
		/paused/
	);
	const rejected = readState();
	await importReading(
		[...apply, '--archive-conflict-at', '2', '--conflict-day', first, '--ack-day', day],
		key
	);
	expect(readState()).toMatchObject({ cursor: 1, saved: rejected.saved, choice: { cursor: 2 } });
	await expect(importReading([...apply, '--select-cursor', '3'], key)).rejects.toThrow(/cursor/);
	expect(await importReading([...apply, '--select-cursor', '1'], key)).toEqual({
		cursor: 1,
		selectedCursor: 1,
		pending: 1
	});
	expect(request).toHaveBeenCalledTimes(2);
	request.mockResolvedValueOnce(Response.json({ cursor: 2 }));
	await importReading([...apply, '--retry'], key);
	expect(JSON.parse(String(request.mock.calls[2][1]?.body))).toEqual({
		account_id: 1,
		cursor: 1,
		aggregates: [rejected.pending[1]]
	});
	expect(readState().conflicts[first]).toEqual(rejected.pending[0]);
	expect(readState().saved[day]).toEqual(rejected.pending[1]);
	expect(await importReading([...apply, ...range, file], key)).toMatchObject({
		changes: 0,
		heldDays: [first]
	});
	expect(request).toHaveBeenCalledTimes(3);
});

it.each([0, 1])(
	'restores the provisional batch after a rejected edit at the next cursor (last receipt %i)',
	async (cursor) => {
		const apply = [...pairing, '--apply'];
		const replace = [...apply, '--replace', ...range, file];
		const archive = [...apply, '--archive-conflict-at'];
		const first = '2026-01-01';
		const third = '2026-01-03';
		const next = String(cursor + 1);
		if (cursor) {
			timers(file, '1767312200,30');
			request.mockResolvedValueOnce(Response.json({ cursor }));
			await importReading(replace, key);
		}
		const original = '1767311940,30\n1767312200,80\n1767398600,20';
		timers(file, original);
		request.mockResolvedValueOnce(new Response(null, { status: 409 }));
		await expect(importReading(replace, key)).rejects.toThrow(/paused/);
		const { pending, saved } = readState();
		await importReading(
			[...archive, next, '--conflict-day', first, '--ack-day', day, '--ack-day', third],
			key
		);
		timers(file, '1767312200,90');
		request.mockResolvedValueOnce(new Response(null, { status: 409 }));
		await expect(importReading(replace, key)).rejects.toThrow(/paused/);
		const [edit] = readState().pending;
		expect(edit).toMatchObject({ day, revision: cursor + 2, values: { reading_seconds: 90 } });
		await importReading([...archive, cursor ? next : '0', '--conflict-day', day], key);
		if (cursor) await importReading([...apply, '--select-cursor', String(cursor)], key);
		expect(readState()).toMatchObject({
			cursor,
			saved,
			choice: { cursor, unaffected: { [day]: pending[1], [third]: pending[2] } },
			localEdits: { [day]: edit }
		});
		const retry = [...apply, '--retry'];
		request.mockRejectedValueOnce(new Error('offline'));
		await expect(importReading(retry, key)).rejects.toThrow(/offline/);
		const body = request.mock.calls.at(-1)?.[1]?.body;
		expect(JSON.parse(String(body))).toEqual({
			account_id: 1,
			cursor,
			aggregates: pending.slice(1)
		});
		request.mockResolvedValueOnce(Response.json({ cursor: cursor + 1 }));
		await importReading(retry, key);
		expect(request.mock.calls.at(-1)?.[1]?.body).toBe(body);
		timers(file, original);
		expect(await importReading(replace, key)).toMatchObject({ changes: 0, heldDays: [first, day] });
		expect(readState()).toMatchObject({
			cursor: cursor + 1,
			saved: { [day]: pending[1], [third]: pending[2] },
			conflicts: { [first]: pending[0] },
			localEdits: { [day]: edit }
		});
		timers(file, '1767312200,95');
		await importReading(replace, key);
		expect(readState().localEdits[day].values.reading_seconds).toBe(95);
		expect(request).toHaveBeenCalledTimes(cursor + 4);
	}
);

it.each([false, true])(
	'recovers a stale cursor and retries only the unrelated held day (interrupted %s)',
	async (interrupted) => {
		const apply = [...pairing, '--apply'];
		const archive = [...apply, '--archive-conflict-at'];
		const first = '2026-01-01';
		timers(file, '1767311940,30');
		request
			.mockRejectedValueOnce(new Error('lost receipt'))
			.mockResolvedValueOnce(new Response(null, { status: 409 }));
		await expect(importReading([...apply, ...range, file], key)).rejects.toThrow(/lost receipt/);
		await expect(importReading([...apply, '--retry'], key)).rejects.toThrow(/paused/);
		await importReading([...archive, '0', '--conflict-day', first], key);
		await expect(
			importReading(
				[...apply, '--select-cursor', '0', '--retry-day', first, '--confirm-unsaved'],
				key
			)
		).rejects.toThrow(/held day/);
		timers(file, '1767311940,40\n1767312200,80');
		request.mockResolvedValueOnce(new Response(null, { status: 409 }));
		await expect(importReading([...apply, ...range, file], key)).rejects.toThrow(/paused/);
		const rejected = readState();
		expect(rejected.cursor).toBe(0);
		expect(rejected.pending).toHaveLength(1);
		await importReading([...archive, '1', '--conflict-day', day], key);
		expect(await importReading([...apply, ...range, file], key)).toMatchObject({
			changes: 0,
			heldDays: [first, day]
		});
		expect(readState().localEdits[day]).toBeUndefined();
		const review = [...apply, '--select-cursor', '1', '--retry-day'];
		await expect(importReading([...review, first, '--confirm-unsaved'], key)).rejects.toThrow(
			/held day/
		);
		await expect(importReading([...review, day], key)).rejects.toThrow(/confirm-unsaved/);
		const selected = [...review, day, '--confirm-unsaved'];
		await expect(importReading(selected, () => 'dsync_' + 'Y'.repeat(43))).rejects.toThrow(
			/Pairing changed/
		);
		if (interrupted) {
			request.mockRejectedValueOnce(new Error('offline'));
			await expect(importReading(selected, key)).rejects.toThrow(/offline/);
			await expect(importReading([...apply, '--select-cursor', '0'], key)).rejects.toThrow(
				/Pending/
			);
			await expect(importReading(selected, key)).rejects.toThrow(/Pending/);
			expect(readState().cursor).toBe(0);
		}
		request.mockResolvedValueOnce(Response.json({ cursor: 2 }));
		expect(await importReading(interrupted ? [...apply, '--retry'] : selected, key)).toEqual({
			uploaded: 1,
			cursor: 2
		});
		expect(JSON.parse(String(request.mock.calls[3][1]?.body))).toEqual({
			account_id: 1,
			cursor: 1,
			aggregates: rejected.pending
		});
		if (interrupted) expect(request.mock.calls[4][1]?.body).toBe(request.mock.calls[3][1]?.body);
		await expect(
			importReading(
				[...apply, '--select-cursor', '2', '--retry-day', day, '--confirm-unsaved'],
				key
			)
		).rejects.toThrow(/held day/);
		expect(await importReading([...apply, ...range, file], key)).toMatchObject({
			changes: 0,
			heldDays: [first]
		});
		expect(readState().conflicts).toEqual(rejected.conflicts);
		expect(readState().localEdits[first].values.reading_seconds).toBe(40);
		expect(request).toHaveBeenCalledTimes(interrupted ? 5 : 4);
	}
);

it.each(['edited', 'saved', 'legacy'])(
	'keeps an %s hold local across restart even with explicit retry confirmation',
	async (reason) => {
		const apply = [...pairing, '--apply'];
		const first = '2026-01-01';
		const cursor = reason === 'saved' ? '1' : '0';
		if (reason === 'saved') {
			timers(file, '1767312200,30');
			request.mockResolvedValueOnce(Response.json({ cursor: 1 }));
			await importReading([...apply, ...range, file], key);
		}
		const archive = [...apply, '--archive-conflict-at', cursor, '--conflict-day'];
		timers(file, '1767311940,30');
		request.mockResolvedValueOnce(new Response(null, { status: 409 }));
		await expect(importReading([...apply, ...range, file], key)).rejects.toThrow(/paused/);
		await importReading([...archive, first], key);
		timers(file, '1767312200,80');
		request.mockResolvedValueOnce(new Response(null, { status: 409 }));
		await expect(importReading([...apply, '--replace', ...range, file], key)).rejects.toThrow(
			/paused/
		);
		await importReading([...archive, day], key);
		const held = readState();
		if (reason === 'legacy') {
			delete held.manualRejections;
			writeFileSync(join(dir, 'reading.json'), JSON.stringify(held));
		}
		if (reason === 'edited') {
			timers(file, '1767312200,90');
			await importReading([...apply, ...range, file], key);
			timers(file, '1767312200,80');
			await importReading([...apply, ...range, file], key);
			expect(readState().localEdits[day].values.reading_seconds).toBe(90);
		}
		const before = readState();
		await expect(
			importReading(
				[...apply, '--select-cursor', cursor, '--retry-day', day, '--confirm-unsaved'],
				key
			)
		).rejects.toThrow(/held day/);
		expect(readState()).toEqual(before);
		expect(readState().conflicts).toEqual(held.conflicts);
		expect(request).toHaveBeenCalledTimes(reason === 'saved' ? 3 : 2);
	}
);

it('splits a timer across a 23-hour local day using the starting offset', async () => {
	timers(file, String(Date.parse('2026-03-29T00:00:00+01:00') / 1000) + ',86400');
	const preview = await importReading([
		'--zone',
		'CET',
		'--from',
		'2026-03-29',
		'--to',
		'2026-03-30',
		file
	]);
	expect(preview).toMatchObject({
		totals: [
			{ offset_minutes: 60, values: { reading_seconds: 82800 } },
			{ offset_minutes: 120, values: { reading_seconds: 3600 } }
		]
	});
});

it('does not upload unavailable, untimed or incompatible input', async () => {
	const args = [...pairing, '--apply', ...range, file];
	timers(file, '1767312000,0\n1767312010,\n');
	expect(await importReading(args, key)).toMatchObject({
		changes: 0,
		skipped: 2,
		unavailableDays: 3,
		regularity: 'Unavailable'
	});
	writeFileSync(file, 'title,page,last_open\nprivate,5,1767312000');
	await expect(importReading(args, key)).rejects.toThrow(/two-column/);
	rmSync(file);
	await expect(importReading(args, key)).rejects.toThrow();
	expect(request).not.toHaveBeenCalled();
});

it('distinguishes known zero from omitted, withdrawn and unavailable duration', async () => {
	request
		.mockResolvedValueOnce(
			Response.json([
				{ ...timed, values: { sessions: 1 } },
				{
					...timed,
					day: '2026-01-01',
					values: { reading_seconds: 0 },
					revision: 2,
					coverage: 'complete'
				},
				{ family: 'reading', day: '2025-12-31', withdrawn: true, revision: 2 }
			])
		)
		.mockResolvedValueOnce(new Response(null, { status: 503 }));
	const view = render(Reading, panel);
	await show();
	await screen.findByText('Reading time');
	expect(fact('Reading time')).toBe('no data');
	expect(fact('Sessions')).toBe('1');
	screen.getByText(/Days with timed reading · 0 of 7/);
	screen.getByText(/Without recorded duration · 6 days/);
	await view.rerender({ ...panel, day: '2026-01-03' });
	expect(request).toHaveBeenCalledTimes(1);
	await show();
	await screen.findByText(/Reading history unavailable/);
	expect(screen.queryByText(/0 of 7/)).toBeNull();
});

it('waits for the Polish reading action and localizes the day, range and coverage', async () => {
	document.documentElement.lang = 'pl';
	request.mockResolvedValueOnce(Response.json([timed]));
	render(Reading, panel);
	screen.getByText('Czytanie');
	expect(request).not.toHaveBeenCalled();
	await show('Pokaż czas czytania');
	await screen.findByText('Czas czytania');
	expect(fact('Czas czytania')).toBe('1 min 31 s');
	expect(fact('Sesje')).toBe('1');
	screen.getByText('Zapisano tylko część dnia');
	screen.getByText(/27 gru 2025 – 2 sty 2026 · Dni z odnotowanym czytaniem · 1 z 7/);
	screen.getByText(/Bez pomiaru czasu · 6 dni/);
	await fireEvent.click(screen.getByText('Źródło i szczegóły'));
	screen.getByText(/Połączone urządzenie · 2 sty 2026 · Wersja 1/);
	screen.getByText(/Niepełny pomiar czasu · 1 dzień/);
	expect(screen.queryByText(/2026-01-02|partial|Version/)).toBeNull();
});

it.each([
	{ change: 'account', props: { ...panel, account: 2 } },
	{ change: 'day', props: { ...panel, day: '2026-01-03' } },
	{ change: 'consent revision', props: { ...panel, consents: [{ ...grant, revision: 5 }] } },
	{
		change: 'revocation',
		props: { ...panel, consents: [{ ...grant, revision: 4, granted: false }] }
	}
])('aborts a stale request on $change and ignores a late success', async ({ props }) => {
	const old = Promise.withResolvers<Response>();
	request.mockReturnValueOnce(old.promise).mockResolvedValueOnce(Response.json([]));
	const view = render(Reading, panel);
	await show();
	const signal = request.mock.calls[0][1]?.signal;
	await view.rerender(props);
	expect(signal?.aborted).toBe(true);
	expect(request).toHaveBeenCalledTimes(1);
	await show();
	await screen.findByText('No reading record for this day.');
	expect(request).toHaveBeenCalledTimes(2);
	const query = new URL(String(request.mock.calls[1][0]), 'https://example.invalid').searchParams;
	expect(query.getAll('account_id')).toEqual([String(props.account)]);
	expect(query.get('to')).toBe(props.day);
	if (!props.consents[0].granted) screen.getByText(/Reading access is off/);
	old.resolve(Response.json([timed]));
	await new Promise((resolve) => setTimeout(resolve, 0));
	screen.getByText('No reading record for this day.');
	expect(screen.queryByText(/1 min 31 s|Days with timed reading/)).toBeNull();
});

it('clears saved totals before a new account request and keeps them hidden on 409', async () => {
	const next = Promise.withResolvers<Response>();
	request.mockResolvedValueOnce(Response.json([timed])).mockReturnValueOnce(next.promise);
	const view = render(Reading, panel);
	await show();
	await screen.findByText(/1 min 31 s/);
	await view.rerender({ ...panel, account: 9 });
	expect(screen.queryByText(/1 min 31 s|Days with timed reading/)).toBeNull();
	expect(request).toHaveBeenCalledTimes(1);
	await show();
	expect(request.mock.calls[1][0]).toBe(
		'/api/sync/aggregates?family=reading&from=2025-12-27&to=2026-01-02&account_id=9'
	);
	next.resolve(Response.json({ detail: 'private error' }, { status: 409 }));
	await screen.findByText(/Account changed/);
	expect(screen.queryByText(/private error|1 min 31 s|Days with timed reading/)).toBeNull();
	expect(request).toHaveBeenCalledTimes(2);
});

it('clears the panel when reading consent disappears and skips invalid owner requests', async () => {
	request.mockResolvedValueOnce(Response.json([timed]));
	const view = render(Reading, panel);
	await show();
	await screen.findByText(/1 min 31 s/);
	await view.rerender({ ...panel, consents: [] });
	expect(screen.queryByText(/1 min 31 s|Days with timed reading|Show reading time/)).toBeNull();
	await view.rerender({ ...panel, consents: [{ ...grant, revision: 0, granted: false }] });
	await view.rerender({ ...panel, account: 0 });
	await view.rerender({ ...panel, account: 1.5 });
	expect(screen.queryByText('Show reading time')).toBeNull();
	expect(request).toHaveBeenCalledTimes(1);
});

it('ignores a late account mismatch after the replacement request succeeds', async () => {
	const stale = Promise.withResolvers<Response>();
	request.mockReturnValueOnce(stale.promise).mockResolvedValueOnce(Response.json([timed]));
	const view = render(Reading, panel);
	await show();
	await view.rerender({ ...panel, account: 2 });
	await show();
	await screen.findByText(/1 min 31 s/);
	stale.resolve(new Response(null, { status: 409 }));
	await new Promise((resolve) => setTimeout(resolve, 0));
	screen.getByText(/1 min 31 s/);
	expect(screen.queryByText(/Account changed/)).toBeNull();
});

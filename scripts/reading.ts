import { createHash } from 'node:crypto';
import {
	existsSync,
	lstatSync,
	mkdirSync,
	readFileSync,
	renameSync,
	rmdirSync,
	writeFileSync
} from 'node:fs';
import { join } from 'node:path';
import { parseArgs } from 'node:util';
import { parseDate, toZoned } from '@internationalized/date';
import { z } from 'zod';

const positive = z.int().positive().max(2147483647);
const aggregate = z.strictObject({
	family: z.literal('reading'),
	day: z.iso.date(),
	offset_minutes: z.int().min(-840).max(840),
	coverage: z.literal('partial'),
	revision: positive,
	values: z.strictObject({
		reading_seconds: z.int().positive().max(90000),
		sessions: z.int().positive().max(10000)
	})
});
type Total = z.infer<typeof aggregate>;
const byDay = z.record(z.iso.date(), aggregate);
const queue = z.strictObject({
	binding: z.string(),
	cursor: z.int().nonnegative(),
	saved: byDay,
	choice: z
		.strictObject({
			cursor: z.int().nonnegative(),
			unaffected: byDay
		})
		.optional(),
	pending: z.array(aggregate).min(1).max(100).optional(),
	rejection: z.int().min(400).max(499).optional(),
	conflicts: byDay,
	manualRejections: z.record(z.iso.date(), z.int().nonnegative()).default({}),
	localEdits: byDay.default({})
});
type Queue = z.infer<typeof queue>;

class ImportError extends Error {}

function intervals(files: string[]) {
	const spans: { start: number; end: number }[] = [];
	let skipped = 0;
	for (const file of files) {
		const [header, ...records] = readFileSync(file, 'utf8').trimEnd().split(/\r?\n/);
		if (header !== 'start_time,duration')
			throw new ImportError('Expected a two-column KOReader timer export.');
		for (const line of records) {
			const [start, seconds] = line.split(',').map(Number);
			if (!/^\d{1,12},\d{1,5}$/.test(line) || start < 1 || seconds < 1 || seconds > 86400) {
				skipped++;
				continue;
			}
			spans.push({ start, end: start + seconds });
		}
	}
	const merged: typeof spans = [];
	for (const span of spans.sort((a, b) => a.start - b.start)) {
		const last = merged.at(-1);
		if (last && last.end >= span.start) last.end = Math.max(last.end, span.end);
		else merged.push(span);
	}
	return { merged, skipped };
}

function sameReading(row: Total, offset: number, seconds: number, sessions: number) {
	return (
		row.offset_minutes === offset &&
		row.values.reading_seconds === seconds &&
		row.values.sessions === sessions
	);
}

function summarize(
	files: string[],
	from: string,
	to: string,
	zone: string,
	state?: Pick<Queue, 'saved' | 'conflicts'>
) {
	const first = parseDate(from);
	const days = parseDate(to).compare(first) + 1;
	if (!files.length || !zone || days < 1 || days > 100) {
		throw new ImportError('Supply timer exports, a time zone and a range of 1–100 days.');
	}
	const { merged, skipped } = intervals(files);
	const changes: Total[] = [];
	const totals: Total[] = [];
	const held: Total[] = [];
	for (let i = 0; i < days; i++) {
		const date = first.add({ days: i });
		const day = date.toString();
		const midnight = toZoned(date, zone);
		const start = midnight.toDate().getTime() / 1000;
		const end = date.add({ days: 1 }).toDate(zone).getTime() / 1000;
		const offset = midnight.offset / 60000;
		let seconds = 0;
		let sessions = 0;
		for (const span of merged) {
			if (span.start >= end) break;
			const overlap = Math.min(end, span.end) - Math.max(start, span.start);
			if (overlap > 0) {
				sessions++;
				seconds += overlap;
			}
		}
		if (!seconds) continue;
		const conflict = state?.conflicts[day];
		const prior = state?.saved[day];
		const same = prior && sameReading(prior, offset, seconds, sessions);
		const total = aggregate.parse({
			family: 'reading',
			day,
			offset_minutes: offset,
			coverage: 'partial',
			revision: conflict?.revision ?? (same ? prior.revision : (prior?.revision ?? 0) + 1),
			values: { reading_seconds: seconds, sessions }
		});
		if (conflict) {
			held.push(total);
			continue;
		}
		totals.push(total);
		if (!same) changes.push(total);
	}
	return {
		preview: {
			source: 'KOReader timers',
			from,
			to,
			skipped,
			totals,
			readingDays: totals.length,
			heldDays: held.map((row) => row.day),
			unavailableDays: days - totals.length - held.length,
			regularity: totals.length
				? totals.length + ' of ' + days + ' days with recorded activity (lower bound)'
				: 'Unavailable',
			changes: changes.length,
			replacements: changes.filter((t) => t.revision > 1).length
		},
		changes,
		held
	};
}

function persist(path: string, state: Queue) {
	writeFileSync(path + '.new', JSON.stringify(state), { mode: 0o600, flag: 'wx', flush: true });
	renameSync(path + '.new', path);
}

// Owner observations remain reversible until a matching upload receipt.
function selectCursor(state: Queue, confirmed: string) {
	const cursor = Number(confirmed);
	if (
		!Number.isSafeInteger(cursor) ||
		(confirmed !== String(state.cursor) && confirmed !== String(state.cursor + 1))
	) {
		throw new ImportError('Confirm the current or next cursor of a rejected 409 batch.');
	}
	return cursor;
}

function outstanding(state: Queue) {
	return state.choice?.cursor === state.cursor ? Object.values(state.choice.unaffected) : [];
}

function retryableDay(state: Queue, day: string) {
	const held = state.conflicts[day];
	if (
		!held ||
		held.day !== day ||
		held.revision !== 1 ||
		!Object.hasOwn(state.manualRejections, day) ||
		state.saved[day] ||
		state.localEdits[day]
	) {
		throw new ImportError(
			'Only an unchanged, unsaved held day rejected at a manual cursor can be retried.'
		);
	}
	return held;
}

function reconcile(
	path: string,
	state: Queue,
	confirmed: string,
	disputed: string[],
	acknowledged: string[]
) {
	const pending = state.pending;
	if (state.rejection !== 409 || !pending) throw new ImportError('Only a 409 can be reconciled.');
	const cursor = selectCursor(state, confirmed);
	const advanced = cursor !== state.cursor;
	const priorRetry = outstanding(state).length > 0;
	const sentAhead = state.choice && state.choice.cursor !== state.cursor;
	const selected = [...disputed, ...acknowledged];
	if (
		(!disputed.length && !(advanced && priorRetry)) ||
		(sentAhead && disputed.length !== pending.length) ||
		new Set(selected).size !== selected.length ||
		selected.some((day) => !pending.some((row) => row.day === day)) ||
		(advanced ? selected.length !== pending.length : acknowledged.length > 0)
	) {
		throw new ImportError(
			'Identify the disputed days and confirm each accepted day only at the next cursor.'
		);
	}
	const unaffected = state.choice?.unaffected ?? {};
	for (const row of pending) {
		if (disputed.includes(row.day)) {
			// A rejected edit does not settle the earlier provisional revision.
			if (sentAhead && unaffected[row.day]?.revision === row.revision - 1) {
				state.localEdits[row.day] = row;
				continue;
			}
			// Only the cursor used for the rejected upload can qualify a new hold.
			if (
				state.choice &&
				!state.conflicts[row.day] &&
				!state.saved[row.day] &&
				row.revision === 1
			) {
				state.manualRejections[row.day] = state.choice.cursor;
			}
			state.conflicts[row.day] ??= row;
			delete unaffected[row.day];
		} else unaffected[row.day] = row;
	}
	state.choice = { cursor, unaffected };
	delete state.pending;
	delete state.rejection;
	persist(path, state);
	return {
		archived: disputed.length,
		provisional: acknowledged.length,
		pending: outstanding(state).length,
		selectedCursor: cursor,
		cursor: state.cursor
	};
}

async function submit(path: string, state: Queue, account: number, origin: string, key: string) {
	const pending = state.pending;
	if (!pending) throw new ImportError('No pending request to retry.');
	for (const row of pending) {
		if (!state.conflicts[row.day]) continue;
		const held = retryableDay(state, row.day);
		if (pending.length !== 1 || JSON.stringify(row) !== JSON.stringify(held)) {
			throw new ImportError('Held request changed. Reconcile in Doctorine.');
		}
	}
	const cursor = state.choice?.cursor ?? state.cursor;
	const response = await fetch(origin + '/api/sync/v1', {
		method: 'POST',
		redirect: 'error',
		credentials: 'omit',
		signal: AbortSignal.timeout(30000),
		headers: { Authorization: 'Bearer ' + key, 'Content-Type': 'application/json' },
		body: JSON.stringify({ account_id: account, cursor, aggregates: pending })
	});
	if (response.status >= 400 && response.status < 500) {
		state.rejection = response.status;
		persist(path, state);
		throw new ImportError(
			'Sync rejected (' + response.status + '). Queue paused. Reconcile in Doctorine.'
		);
	}
	if (!response.ok || (await response.json()).cursor !== cursor + 1) {
		throw new ImportError('Receipt unconfirmed. Keep the queue for an exact retry.');
	}
	if (state.choice && cursor > state.cursor) Object.assign(state.saved, state.choice.unaffected);
	for (const row of pending) {
		state.saved[row.day] = row;
		delete state.conflicts[row.day];
		delete state.manualRejections[row.day];
	}
	state.cursor = cursor + 1;
	delete state.choice;
	delete state.pending;
	persist(path, state);
	return { uploaded: pending.length, cursor: state.cursor };
}

function deviceKey() {
	if (process.stdin.isTTY) throw new ImportError('Pipe the device key from protected storage.');
	return readFileSync(0, 'utf8').trim();
}

export async function importReading(args: string[], readKey = deviceKey) {
	const { values, positionals } = parseArgs({
		args,
		allowPositionals: true,
		options: {
			from: { type: 'string' },
			to: { type: 'string' },
			zone: { type: 'string' },
			state: { type: 'string' },
			origin: { type: 'string' },
			account: { type: 'string' },
			client: { type: 'string' },
			consent: { type: 'string' },
			apply: { type: 'boolean' },
			'archive-conflict-at': { type: 'string' },
			'select-cursor': { type: 'string' },
			'retry-day': { type: 'string' },
			'confirm-unsaved': { type: 'boolean' },
			'conflict-day': { type: 'string', multiple: true },
			'ack-day': { type: 'string', multiple: true },
			retry: { type: 'boolean' },
			replace: { type: 'boolean' }
		}
	});
	const { from = '', to = '', zone = '', state: dir, origin = '', apply, retry, replace } = values;
	const confirmed = values['archive-conflict-at'];
	const selection = values['select-cursor'];
	const retryDay = values['retry-day'];
	if (values['confirm-unsaved'] && retryDay === undefined)
		throw new ImportError('Confirm only one specific retry day.');
	if (retryDay !== undefined && selection === undefined)
		throw new ImportError('Confirm the cursor for the selected retry day.');
	if (
		confirmed === undefined &&
		(values['conflict-day'] || (selection === undefined && values['ack-day']))
	) {
		throw new ImportError('Day selections require --archive-conflict-at.');
	}
	if (
		(retry || confirmed !== undefined || selection !== undefined) &&
		(!apply ||
			positionals.length ||
			from ||
			to ||
			replace ||
			[!!retry, confirmed !== undefined, selection !== undefined].filter(Boolean).length > 1)
	) {
		throw new ImportError(
			'Choose one recovery action with --apply and the original pairing. Omit dates and exports.'
		);
	}
	if (!dir && !apply && !origin && !values.account && !values.client && !values.consent) {
		return summarize(positionals, from, to, zone).preview;
	}
	if (!dir || !zone || !origin.startsWith('https://') || new URL(origin).origin !== origin) {
		throw new ImportError(
			'Pairing requires a private state directory, time zone and HTTPS origin.'
		);
	}
	const account = positive.parse(Number(values.account));
	const client = positive.parse(Number(values.client));
	const consent = positive.parse(Number(values.consent));
	const key = readKey();
	if (!/^dsync_[\w-]{43}$/.test(key))
		throw new ImportError('Supply the device key on standard input.');
	const binding = createHash('sha256')
		.update(JSON.stringify([origin, account, client, 'reading', consent, zone, key]))
		.digest('hex');
	if (!existsSync(dir) && apply && !retry && confirmed === undefined && selection === undefined)
		mkdirSync(dir, { mode: 0o700 });
	const info = lstatSync(dir);
	if (!info.isDirectory() || info.mode & 0o077 || info.uid !== process.getuid?.()) {
		throw new ImportError('Use a private directory owned by this user.');
	}
	const lock = join(dir, 'reading.lock');
	const path = join(dir, 'reading.json');
	if (apply) mkdirSync(lock);
	try {
		const state: Queue = existsSync(path)
			? queue.parse(JSON.parse(readFileSync(path, 'utf8')))
			: { binding, cursor: 0, saved: {}, conflicts: {}, manualRejections: {}, localEdits: {} };
		if (state.binding !== binding)
			throw new ImportError('Pairing changed. Reconcile in Doctorine.');
		if (confirmed !== undefined) {
			return reconcile(
				path,
				state,
				confirmed,
				values['conflict-day'] ?? [],
				values['ack-day'] ?? []
			);
		}
		if (state.rejection) throw new ImportError('Queue paused. Reconcile in Doctorine.');
		if (retry) {
			if (!state.pending && outstanding(state).length) {
				state.pending = outstanding(state);
				persist(path, state);
			}
			return await submit(path, state, account, origin, key);
		}
		if (state.pending)
			throw new ImportError('Pending request. Reconcile or explicitly retry before importing.');
		if (selection !== undefined) {
			const cursor = selectCursor(state, selection);
			if (!state.choice) {
				if (retryDay === undefined || cursor !== state.cursor)
					throw new ImportError('No reversible cursor choice.');
				state.choice = { cursor, unaffected: {} };
			}
			const verified = values['ack-day'] ?? [];
			const required =
				cursor > state.cursor && state.choice.cursor === state.cursor
					? Object.keys(state.choice.unaffected)
					: [];
			if (verified.length !== required.length || required.some((day) => !verified.includes(day)))
				throw new ImportError('Confirm each accepted day when selecting the next cursor.');
			state.choice.cursor = cursor;
			const remaining = outstanding(state);
			if (retryDay === undefined) {
				persist(path, state);
				return { cursor: state.cursor, selectedCursor: cursor, pending: remaining.length };
			}
			if (remaining.length) throw new ImportError('Retry unaffected rows first.');
			const held = retryableDay(state, retryDay);
			if (!values['confirm-unsaved'])
				throw new ImportError(
					'Verify the day has no record or withdrawal before using --confirm-unsaved.'
				);
			state.pending = [held];
			persist(path, state);
			return await submit(path, state, account, origin, key);
		}
		if (outstanding(state).length)
			throw new ImportError('Use --retry for the unaffected days first.');
		const { preview, changes, held } = summarize(positionals, from, to, zone, {
			saved: state.choice ? { ...state.saved, ...state.choice.unaffected } : state.saved,
			conflicts: { ...state.localEdits, ...state.conflicts }
		});
		if (!apply) return preview;
		if (preview.replacements && !replace)
			throw new ImportError('Check the preview and use --replace for corrections.');
		let edited = false;
		for (const row of held) {
			const { reading_seconds, sessions } = row.values;
			const original =
				state.conflicts[row.day] ?? state.choice?.unaffected[row.day] ?? state.saved[row.day];
			const last = state.localEdits[row.day];
			if (
				(original && sameReading(original, row.offset_minutes, reading_seconds, sessions)) ||
				(last && sameReading(last, row.offset_minutes, reading_seconds, sessions))
			)
				continue;
			state.localEdits[row.day] = row;
			edited = true;
		}
		if (!changes.length) {
			if (edited) persist(path, state);
			return preview;
		}
		state.pending = changes;
		persist(path, state);
		const receipt = await submit(path, state, account, origin, key);
		return { ...preview, ...receipt };
	} finally {
		if (apply) rmdirSync(lock);
	}
}

if (import.meta.main) {
	try {
		console.log(JSON.stringify(await importReading(process.argv.slice(2)), null, 2));
	} catch (error) {
		console.error(
			error instanceof ImportError
				? error.message
				: 'Import unavailable. Check export, dates, pairing and local state. Retain any pending request.'
		);
		process.exitCode = 1;
	}
}

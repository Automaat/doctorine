import { formatMinutes } from './format';
import type { Entry } from '../routes/journal/journal';

export interface PhotographyDay {
	family: string;
	day: string;
	coverage?: 'partial' | 'complete';
	withdrawn?: boolean;
	values?: Partial<
		Record<'captures' | 'imports' | 'edits' | 'observed_seconds' | 'inferred_seconds', number>
	>;
}

export function previousDay(day: string) {
	if (day === '0001-01-01') return day;
	return new Date(Date.parse(day) - 86400000).toISOString().slice(0, 10);
}

function offset(stamp: string) {
	return stamp.endsWith('Z') ? '+00:00' : stamp.slice(-6);
}

/**
 * Adds up timed photography entries on a day, counting overlaps once. An entry across midnight with
 * two offsets is left out, because the offsets alone do not place the clock change.
 */
export function observedPhotography(day: string, entries: Entry[]) {
	const intervals: [number, number][] = [];
	for (const entry of entries) {
		const { observed_at: start, ended_at: end } = entry;
		if (
			entry.source !== 'doctorine' ||
			entry.withdrawn ||
			entry.kind !== 'hobby' ||
			!['photography', 'fotografia'].includes(entry.activity?.trim().toLowerCase() ?? '') ||
			!end ||
			start.slice(0, 10) > day ||
			end.slice(0, 10) < day
		)
			continue;

		let from = Date.parse(start);
		let to = Date.parse(end);
		if (start.slice(0, 10) !== end.slice(0, 10)) {
			if (offset(start) !== offset(end)) continue;
			const midnight = Date.parse(day + 'T00:00:00' + offset(start));
			from = Math.max(from, midnight);
			to = Math.min(to, midnight + 86400000);
		}
		if (to > from) intervals.push([from, to]);
	}
	if (!intervals.length) return;
	let elapsed = 0;
	let through = -Infinity;
	for (const [from, to] of intervals.sort(([a], [b]) => a - b)) {
		elapsed += Math.max(0, to - Math.max(from, through));
		through = Math.max(through, to);
	}
	return Math.round(elapsed / 1000);
}

export function photographyDuration(seconds?: number) {
	if (seconds === undefined) return null;
	if (seconds < 60) return seconds + ' s';
	return formatMinutes(seconds / 60);
}

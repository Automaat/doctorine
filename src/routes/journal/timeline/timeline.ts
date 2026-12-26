import { formatDate } from '$lib/format';
import { tr } from '$lib/i18n';
import { measureText, metricName } from '$lib/metrics';
import { scales, type Entry } from '../journal';

export interface Period extends Entry {
	context: string;
}
export interface Clock {
	started_at: string;
	ended_at: string;
	start_offset_minutes: number | null;
	end_offset_minutes: number | null;
	start_provenance: string;
	end_provenance: string;
	kind: string;
	category?: string;
	source_id: string;
	profile: string;
	day: string;
}
interface Reading {
	source_id: string;
	profile: string;
	metric: string;
	definition: string;
	value: number;
	unit: string;
	quality: string;
	original_day: string;
	alignment: string;
}
export type Measure = 'energy' | 'mood' | 'sleepiness';
export interface Day {
	changes?: Partial<Record<Measure, number>>;
	day: string;
	labels: string[] | null;
	conflicts: string[] | null;
	after_return: number[] | null;
	clock_status: string;
	clocks: Clock[] | null;
	ratings:
		| {
				source: string;
				observed_at: string;
				provenance?: string;
				sleepiness?: number;
				telegram_context?: string;
				received_at?: string;
				score?: string;
				value?: number;
				mood?: number;
				energy?: number;
				recovery?: number;
		  }[]
		| null;
	readings: Reading[] | null;
	signals:
		| {
				source: string;
				label: string;
				as_of: string;
				presence?: { home_seconds: number; away_seconds: number; gap_seconds: number };
		  }[]
		| null;
}
export type Rating = NonNullable<Day['ratings']>[number];

export interface Report {
	account_id: number;
	journal_enabled: boolean;
	telegram_reporting: boolean;
	telegram_history?: 'new' | 'all';
	periods: Period[];
	days: Day[];
}

export function score(rating: Rating, key: Measure) {
	return rating.score === key ? rating.value : rating[key];
}

/** Counts the days of a week that hold at least one value of each kind. */
export function coverage(days: Day[], enabled: boolean) {
	const metrics = (keys: string[]) =>
		days.filter((d) => d.readings?.some((r) => keys.includes(r.metric))).length;
	const scores = (key: Measure | 'recovery') =>
		days.filter((d) =>
			d.ratings?.some((r) => (key === 'recovery' ? r.recovery : score(r, key)) !== undefined)
		).length;
	const device = [
		{ label: tr('Sen', 'Sleep'), days: metrics(['sleep']) },
		{ label: 'HRV', days: metrics(['hrv']) },
		{ label: tr('Ruch', 'Activity'), days: metrics(['session', 'steps', 'activity']) }
	];
	if (!enabled) return device;
	return [
		...device,
		{ label: tr('Nastrój', 'Mood'), days: scores('mood') },
		{ label: tr('Energia', 'Energy'), days: scores('energy') },
		{ label: tr('Senność', 'Sleepiness'), days: scores('sleepiness') },
		{ label: tr('Regeneracja', 'Recovery'), days: scores('recovery') }
	];
}

/** One day's own ratings and measurements, each named once with all its values in time order. */
export function dayFacts(day: Day): { label: string; value: string }[] {
	const facts = new Map<string, string[]>();
	const add = (label: string, value: string) =>
		facts.set(label, [...(facts.get(label) ?? []), value]);
	for (const rating of (day.ratings ?? []).toSorted(
		(a, b) => Date.parse(a.observed_at) - Date.parse(b.observed_at)
	)) {
		if (rating.source === 'telegram') {
			const context = telegramContext(rating.telegram_context);
			const key =
				rating.score ??
				(rating.energy !== undefined ? 'energy' : rating.mood !== undefined ? 'mood' : undefined);
			const value = rating.value ?? rating.energy ?? rating.mood;
			if (key && value !== undefined) {
				const receipt = telegramReceipt(day.day, rating.received_at);
				add(scales()[key] ?? key, `${value}/5 · Telegram · ${context} · ${receipt}`);
			}
			continue;
		}
		if (rating.energy) add(tr('Energia', 'Energy'), `${rating.energy}/5`);
		if (rating.mood) add(tr('Nastrój', 'Mood'), `${rating.mood}/5`);
		if (rating.sleepiness) add(tr('Senność', 'Sleepiness'), `${rating.sleepiness}/5`);
		if (rating.recovery) add(tr('Regeneracja', 'Recovery'), `${rating.recovery}/5`);
	}
	const order = ['sleep', 'hrv', 'session', 'steps'];
	const rank = (metric: string) => (order.indexOf(metric) + order.length + 1) % (order.length + 1);
	for (const reading of (day.readings ?? []).toSorted((a, b) => rank(a.metric) - rank(b.metric)))
		add(readingName(reading), measureText(reading.value, reading.unit));
	return [...facts].map(([label, values]) => ({ label, value: values.join(', ') }));
}

export function telegramReceipt(day: string, received?: string) {
	if (!received) return tr('czas odpowiedzi nieznany', 'reply time unknown');
	const date = received.slice(0, 10) === day ? '' : `${formatDate(received)}, `;
	const offset = received.endsWith('Z') ? '' : received.slice(-6);
	return `${tr('odebrano', 'received')} ${date}${received.slice(11, 16)} UTC${offset}`;
}

export function telegramContext(kind?: string) {
	switch (kind) {
		case 'morning':
			return tr('ankieta poranna', 'morning interview');
		case 'daytime':
			return tr('ankieta dzienna', 'daytime interview');
		case 'evening':
			return tr('ankieta wieczorna', 'evening interview');
		case 'menu':
			return tr('pojedyncza ocena', 'individual rating');
		default:
			return tr('nieznany kontekst', 'unknown context');
	}
}

export function readingName(reading: Reading) {
	return reading.metric === 'activity'
		? tr('Aktywność', 'Activity')
		: metricName(reading.metric, reading.definition);
}

/** What the labels or clocks of a day disagree about. */
export function conflictName(conflict: string) {
	const names: Record<string, string> = {
		schedule: tr('typ dnia', 'type of day'),
		presence: tr('miejsce pobytu', 'where you were')
	};
	return names[conflict] ?? tr('godziny z urządzeń', 'device clocks');
}

export function clockStatus(status: string) {
	const names: Record<string, string> = {
		absent: tr('brak informacji o strefie', 'no time zone evidence'),
		stale: tr('strefa znana tylko z poprzedniego dnia', 'time zone known only from the day before'),
		unknown: tr('strefa nieznana', 'time zone unknown'),
		profile: tr('strefa z ustawień profilu', 'time zone from the profile'),
		device: tr('strefa z urządzenia', 'time zone from the device')
	};
	return names[status] ?? names.unknown;
}

export function shiftDay(day: string, by: number) {
	const d = new Date(day + 'T00:00:00Z');
	if (!Number.isFinite(d.getTime()) || d.toISOString().slice(0, 10) !== day) return '';
	d.setUTCDate(d.getUTCDate() + by);
	return d.getUTCFullYear() > 0 && d.getUTCFullYear() <= 9999 ? d.toISOString().slice(0, 10) : '';
}

/** Prints an instant on the clock it was recorded with, never on the reader's own. */
export function clockText(at: string, offset: number | null, provenance: string) {
	const origin: Record<string, string> = {
		device: tr('z urządzenia', 'from the device'),
		profile: tr('z profilu', 'from the profile')
	};
	if (offset === null)
		return `${formatDate(at)}, ${at.slice(11, 16)} UTC, ${tr('strefa nieznana', 'time zone unknown')}`;
	const local = new Date(Date.parse(at) + offset * 60000).toISOString();
	const pad = (n: number) => String(n).padStart(2, '0');
	const zone = `${offset < 0 ? '-' : '+'}${pad(Math.floor(Math.abs(offset) / 60))}:${pad(Math.abs(offset) % 60)}`;
	return `${formatDate(local)}, ${local.slice(11, 16)} UTC${zone}, ${origin[provenance] ?? tr('strefa nieznana', 'time zone unknown')}`;
}

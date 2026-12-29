import { formatNumber } from '$lib/format';
import { extraScales } from './evening';
import { count, tr } from '$lib/i18n';

/** The rating questions in the order the forms ask them. */
export function scales(): Record<string, string> {
	return {
		energy: tr('Energia', 'Energy'),
		sleepiness: tr('Senność', 'Sleepiness'),
		mood: tr('Nastrój', 'Mood'),
		getting_up: tr('Trudność ze wstaniem', 'Difficulty getting out of bed'),
		morning_drive: tr('Chęć rozpoczęcia dnia', 'Drive to start the day'),
		morning_rest: tr('Wypoczęcie po przebudzeniu', 'Rested on waking'),
		interest: tr('Zainteresowanie', 'Interest'),
		desire_to_act: tr('Chęć działania', 'Drive to act'),
		initiation_difficulty: tr('Trudność z rozpoczęciem', 'Difficulty getting started'),
		pleasure: tr('Przyjemność', 'Enjoyment'),
		directed_focus: tr(
			'Łatwość skupienia na wybranym zajęciu',
			'Ease of focusing on the intended task'
		),
		switch_difficulty: tr('Trudność ze zmianą zajęcia', 'Difficulty switching tasks'),
		sensory_overload: tr('Przeciążenie bodźcami', 'Sensory overload'),
		focus: tr('Skupienie', 'Focus'),
		overload: tr('Przeciążenie', 'Overload'),
		day_rating: tr('Ocena dnia', 'The day overall'),
		libido: tr('Libido', 'Libido')
	};
}

/** What 1 and 5 mean on each scale. These words are part of the measurement. */
export function anchors(): Record<string, [string, string]> {
	return {
		energy: [tr('brak energii', 'no energy'), tr('bardzo dużo energii', 'a lot of energy')],
		sleepiness: [tr('brak senności', 'not sleepy'), tr('bardzo duża senność', 'very sleepy')],
		mood: [tr('bardzo zły', 'very bad'), tr('bardzo dobry', 'very good')],
		getting_up: [tr('bez problemu', 'no difficulty'), tr('bardzo trudno', 'very difficult')],
		morning_drive: [tr('brak chęci', 'no drive'), tr('bardzo duża chęć', 'very high drive')],
		morning_rest: [tr('brak wypoczęcia', 'not rested'), tr('pełne wypoczęcie', 'fully rested')],
		interest: [tr('brak', 'none'), tr('bardzo duże', 'very high')],
		desire_to_act: [tr('brak chęci', 'no drive'), tr('bardzo duża chęć', 'a lot of drive')],
		initiation_difficulty: [
			tr('bez trudności', 'no difficulty'),
			tr('bardzo duża trudność', 'very difficult')
		],
		pleasure: [
			tr('brak przyjemności', 'no enjoyment'),
			tr('bardzo duża przyjemność', 'a lot of enjoyment')
		],
		directed_focus: [tr('bardzo trudno', 'very hard'), tr('bardzo łatwo', 'very easy')],
		switch_difficulty: [tr('bez trudności', 'no difficulty'), tr('bardzo trudno', 'very hard')],
		sensory_overload: [tr('wcale', 'not at all'), tr('bardzo mocno', 'very much')],
		focus: [tr('brak skupienia', 'no focus'), tr('pełne skupienie', 'full focus')],
		overload: [tr('brak przeciążenia', 'no overload'), tr('bardzo duże', 'very high')],
		day_rating: [
			tr('bardzo zły dzień', 'a very bad day'),
			tr('bardzo dobry dzień', 'a very good day')
		],
		libido: [tr('brak ochoty', 'no desire'), tr('bardzo duża ochota', 'a lot of desire')],
		involvement: [tr('brak', 'none'), tr('pełne', 'fully engaged')],
		satisfaction: [tr('brak', 'none'), tr('bardzo duża', 'very high')],
		tension: [tr('brak', 'none'), tr('bardzo duże', 'very high')],
		mood_change: [tr('stabilny', 'steady'), tr('duże wahania', 'large swings')],
		intensity: [tr('bardzo małe', 'very low'), tr('bardzo duże', 'very high')],
		recovery: [tr('brak regeneracji', 'not restored'), tr('pełna regeneracja', 'fully restored')]
	};
}

export type Attempt = 'attempted' | 'tried_not_started' | 'no_attempt' | 'no_opportunity';

export function attempts(): Record<Attempt, string> {
	return {
		attempted: tr('Czynność zaczęta', 'Activity started'),
		tried_not_started: tr('Była próba, ale bez rozpoczęcia', 'Tried but did not start'),
		no_attempt: tr('Była okazja, bez próby', 'Had the chance, did not try'),
		no_opportunity: tr('Nie było okazji', 'Had no chance')
	};
}

/** Kinds only the owner can report. A paired device cannot send or correct them. */
export const personalKinds = ['sleepiness', 'yawning', 'social_load', 'absorption', 'rest'];

export function kinds(): Record<string, string> {
	return {
		check_in: tr('Samopoczucie', 'How I feel'),
		sleepiness: tr('Senność w tej chwili', 'Sleepiness right now'),
		yawning: tr('Ziewanie', 'Yawning'),
		nap: tr('Drzemka', 'Nap'),
		caffeine: tr('Kofeina', 'Caffeine'),
		meal: tr('Posiłek', 'Meal'),
		symptom: tr('Objaw', 'Symptom'),
		supplement: tr('Suplement przyjęty', 'Supplement taken'),
		supplement_missed: tr('Suplement pominięty', 'Supplement missed'),
		hobby: tr('Hobby', 'Hobby'),
		rest: tr('Odpoczynek', 'Rest'),
		focus: tr('Skupienie', 'Focus'),
		energy: tr('Energia', 'Energy'),
		absorption: tr('Pochłonięcie czynnością', 'Deep absorption'),
		social_load: tr('Obciążenie społeczne', 'Social load'),
		sensory_load: tr('Obciążenie bodźcami', 'Sensory load')
	};
}

/** Names of the day labels a person sets by hand. */
export function contexts(): Record<string, string> {
	return {
		workday: tr('Dzień roboczy', 'Workday'),
		weekend: tr('Weekend', 'Weekend'),
		leave: tr('Wolne', 'Day off'),
		home: tr('W domu', 'At home'),
		away: tr('Poza domem', 'Away'),
		travel: tr('Podróż', 'Trip')
	};
}

export const units: Record<string, string[]> = {
	caffeine: ['mg', 'ml'],
	meal: ['g', 'kcal'],
	supplement: ['dose', 'mg']
};

export function unitLabel(unit: string) {
	return unit === 'dose' ? tr('porcja', 'dose') : unit;
}

export interface Consent {
	source: string;
	purpose: string;
	granted: boolean;
	revision: number;
}
export interface Evening {
	emotions?: string[];
	signals?: string[];
	influences?: string[];
	note?: string;
}
export interface Morning {
	wake?: 'alarm' | 'natural' | 'other';
	snoozes?: number;
	awake_minutes?: number;
	awakenings?: boolean;
	anxiety?: boolean;
	fog?: boolean;
}

export function wakeOptions() {
	return {
		natural: tr('Samodzielnie', 'Naturally'),
		alarm: tr('Budzik', 'Alarm'),
		other: tr('Inaczej', 'Other')
	};
}

export function morningQuestions() {
	return {
		awakenings: tr('Pamiętasz wybudzenia w nocy?', 'Do you remember waking during the night?'),
		anxiety: tr('Niepokój po przebudzeniu?', 'Anxious on waking?'),
		fog: tr('Zamglenie umysłowe?', 'Brain fog?')
	};
}

export function morningSummary(m: Morning) {
	const answers: string[] = [];
	if (m.wake) answers.push(wakeOptions()[m.wake]);
	if (m.snoozes !== undefined)
		answers.push(tr('Drzemki budzika', 'Alarm snoozes') + ' · ' + m.snoozes);
	if (m.awake_minutes !== undefined)
		answers.push(tr('Od pobudki', 'Since waking') + ' · ' + m.awake_minutes + ' min');
	const labels = morningQuestions();
	for (const key of Object.keys(labels) as (keyof typeof labels)[]) {
		if (m[key] !== undefined)
			answers.push(labels[key] + ' ' + (m[key] ? tr('Tak', 'Yes') : tr('Nie', 'No')));
	}
	return answers;
}

export function observationQuestions() {
	return {
		yawned: tr('Czy teraz ziewasz?', 'Are you yawning now?'),
		bored: tr('Czy teraz się nudzisz?', 'Are you bored now?'),
		uneasy: tr('Czy teraz czujesz niepokój?', 'Do you feel uneasy now?'),
		single_topic: tr('Czy pochłonął Cię jeden temat?', 'Did a single topic absorb you?')
	};
}

export type CheckContext = {
	yawned?: boolean;
	bored?: boolean;
	uneasy?: boolean;
	after_start_difficulty?: number;
};

export interface Entry extends CheckContext {
	single_topic?: boolean;
	morning?: Morning;
	evening?: Evening;
	source: string;
	client_id: string;
	revision: number;
	withdrawn?: boolean;
	observed_at: string;
	day?: string;
	timezone?: string;
	ended_at?: string;
	kind: string;
	context?: string;
	confirmed?: boolean;
	provenance?: 'routine' | 'spontaneous';
	activity_attempt?: Attempt;
	scores?: Record<string, number>;
	activity?: string;
	intensity?: number;
	recovery?: number;
	amount?: number;
	unit?: string;
}

function signalNames(): Record<string, string> {
	return {
		signal_absorbed: tr(
			'Wciągnąłem się i trudno mi przestać',
			'I’m absorbed and it’s hard to stop'
		),
		signal_stuck: tr(
			'Chcę coś zrobić, ale nie mogę zacząć',
			'I want to do something but can’t get started'
		),
		signal_racing: tr('Mam za dużo myśli naraz', 'Too many thoughts at once'),
		signal_scattered: tr('Skaczę między zadaniami', 'I keep switching between tasks'),
		signal_quiet: tr('Potrzebuję ciszy i odcięcia się', 'I need quiet and time away'),
		signal_unclear: tr('Trudno mi określić, co czuję', 'I can’t tell how I feel'),
		signal_yawning: tr('Intensywnie ziewam', 'I’m yawning a lot'),
		signal_drained: tr('Jestem wyczerpany psychicznie', 'I’m mentally exhausted')
	};
}

/** Names an entry. The routine check-in has its own name, so later ones stay distinct. */
export function entryTitle(entry: Entry): string {
	if (entry.morning) return tr('Poranek', 'Morning');
	if (entry.kind === 'evening') return tr('Podsumowanie dnia', 'Evening summary');
	if (entry.kind === 'context') return contexts()[entry.context ?? ''] ?? '';
	if (entry.kind === 'check_in' && entry.provenance === 'routine')
		return tr('Codzienna ocena', 'Daily check-in');
	return kinds()[entry.kind] ?? signalNames()[entry.kind] ?? entry.kind;
}

export function amountText(entry: Entry): string {
	if (entry.kind === 'caffeine') {
		const unknown = tr('Dawka kofeiny nieznana', 'Caffeine dose unknown');
		if (entry.amount === undefined) return unknown;
		const value = formatNumber(entry.amount, { maximumSignificantDigits: 17 });
		if (entry.unit === 'mg') return `${value} mg`;
		return entry.unit === 'ml' ? `${value} ml · ${unknown}` : unknown;
	}
	if (entry.amount === undefined) return '';
	if (entry.unit === 'dose')
		return count(entry.amount, ['porcja', 'porcje', 'porcji'], ['dose', 'doses']);
	return `${formatNumber(entry.amount)} ${entry.unit ?? ''}`.trim();
}

/** The ratings of an entry, named and in the order the form asks for them. */
export function entryScores(entry: Entry): [string, number][] {
	const names = entry.evening ? { ...scales(), ...extraScales() } : scales();
	const scores: [string, number][] = Object.keys(names)
		.filter((field) => entry.scores?.[field])
		.map((field) => [
			field === 'pleasure' && entry.activity_attempt === 'attempted'
				? tr('Przyjemność po rozpoczęciu', 'Enjoyment after starting')
				: names[field],
			entry.scores?.[field] ?? 0
		]);
	if (entry.after_start_difficulty !== undefined)
		scores.push([afterStartLabel(), entry.after_start_difficulty]);
	if (entry.intensity) scores.push([intensityName(entry.kind), entry.intensity]);
	if (entry.recovery) scores.push([tr('Regeneracja', 'Recovery'), entry.recovery]);
	return scores;
}

export function afterStartLabel() {
	return tr(
		'Trudność z kontynuowaniem tej samej czynności',
		'Difficulty continuing the same activity'
	);
}

function intensityName(kind: string) {
	return kind === 'sleepiness' ? tr('Senność', 'Sleepiness') : tr('Nasilenie', 'Intensity');
}

/** The reader's own offset at a local clock time such as "2026-07-14T08:15". */
export function localOffset(clock: string): string | undefined {
	const date = new Date(clock);
	return Number.isFinite(date.getTime()) ? offsetOf(localTime(date)) : undefined;
}

export function validOffset(offset: string) {
	return /^[+-](?:(?:0\d|1[0-3]):[0-5]\d|14:00)$/.test(offset) && offset !== '-00:00';
}

/** The offset a timestamp was recorded with, such as "+01:00". */
export function offsetOf(stamp: string) {
	return stamp.endsWith('Z') ? '+00:00' : stamp.slice(-6);
}

/** Present related answers together, keeping each original entry and its own actions. */
export function journalGroups(entries: Entry[]) {
	const groups = new Map<string, Entry[]>();
	for (const entry of entries.toReversed()) {
		const stamp = entry.observed_at;
		const grouped =
			entry.kind === 'check_in' &&
			entry.provenance !== 'routine' &&
			!entry.withdrawn &&
			!entry.activity_attempt &&
			entry.yawned === undefined &&
			entry.bored === undefined &&
			entry.uneasy === undefined &&
			!entry.ended_at &&
			stamp &&
			Object.keys(entry.scores ?? {}).length > 0;
		const key = grouped
			? JSON.stringify([
					entry.source,
					entry.provenance,
					stamp.slice(0, 13),
					offsetOf(stamp),
					entry.timezone
				])
			: entry.source + '/' + entry.client_id;
		const group = groups.get(key);
		if (group) group.push(entry);
		else groups.set(key, [entry]);
	}
	return groups;
}

export function localTime(date: Date) {
	const offsetMinutes = -date.getTimezoneOffset();
	const abs = Math.abs(offsetMinutes);
	const pad = (n: number) => String(n).padStart(2, '0');
	return (
		new Date(date.getTime() + offsetMinutes * 60000).toISOString().slice(0, 19) +
		(offsetMinutes < 0 ? '-' : '+') +
		pad(Math.floor(abs / 60)) +
		':' +
		pad(abs % 60)
	);
}

/** `Date.parse` truncates the sub-millisecond precision the API accepts. */
function subMillisecond(stamp: string) {
	return Number((stamp.match(/\.(\d+)/)?.[1] ?? '').padEnd(6, '0').slice(3));
}

export function endAfterMinutes(observedAt: string, duration: number, offset: string) {
	const start = Date.parse(observedAt.replace(/(?:Z|[+-]\d\d:\d\d)$/, 'Z'));
	const micros = subMillisecond(observedAt) + Math.round(duration * 60000000);
	const localEnd = new Date(start + Math.floor(micros / 1000));
	const tail = String(micros % 1000)
		.padStart(3, '0')
		.replace(/0+$/, '');
	return (localEnd.toISOString().slice(0, -1) + tail).replace(/\.000$/, '') + offset;
}

export function minutes(entry: Entry) {
	if (!entry.ended_at) return undefined;
	const ms = Date.parse(entry.ended_at) - Date.parse(entry.observed_at);
	return (
		(ms * 1000 + subMillisecond(entry.ended_at) - subMillisecond(entry.observed_at)) / 60000000
	);
}

/**
 * Reads one Polish event or a caffeine entry in either language. Reject ambiguous local times.
 */
export function propose(text: string, day: string): Partial<Entry> | null {
	const phrase = text.toLocaleLowerCase('pl').trim().replace(/\s+/g, ' ');
	const rating =
		/^(energia|nastrój|skupienie|senność) ([1-5])(?:\/5)? (?:o )?(\d{1,2}:\d{2})$/.exec(phrase);
	const event =
		/^(drzemka|hobby|skupienie|kawa|posiłek) (?:o )?(\d{1,2}:\d{2})(?: (?:przez )?(\d{1,4}) (min|minut|minuty))?$/.exec(
			phrase
		);
	// A minus attached to the time can start a range. Three decimal places can indicate grouping.
	const caffeine =
		/^(?:kawa|kofeina|coffee|caffeine) (?:(?:o|at) )?(\d{1,2}:\d{2})((?: ?\+| -)\d\d:\d\d)?(?: (\d{1,6}(?:[.,]\d{1,2})?) ?(mg|ml))?$/.exec(
			phrase
		);
	const clock = rating?.[3] ?? event?.[2] ?? caffeine?.[1];
	if (!clock || !/^([01]?\d|2[0-3]):[0-5]\d$/.test(clock)) return null;
	const local = day + 'T' + clock.padStart(5, '0');
	const offset = caffeine?.[2]?.trim();
	if (offset && !validOffset(offset)) return null;
	const observed_at = offset ? local + ':00' + offset : unambiguousTime(local);
	if (!observed_at) return null;
	if (caffeine) {
		const kind = 'caffeine';
		if (!caffeine[3]) return { observed_at, kind };
		const amount = Number(caffeine[3].replace(',', '.'));
		const unit = caffeine[4];
		if (amount > 100000 || (amount === 0 && unit !== 'mg')) return null;
		return { observed_at, kind, amount, unit };
	}
	if (rating) {
		const keys: Record<string, string> = {
			energia: 'energy',
			nastrój: 'mood',
			skupienie: 'focus',
			senność: 'sleepiness'
		};
		return { observed_at, kind: 'check_in', scores: { [keys[rating[1]]]: Number(rating[2]) } };
	}
	if (!event) return null;
	const keys: Record<string, string> = {
		drzemka: 'nap',
		hobby: 'hobby',
		skupienie: 'focus',
		kawa: 'caffeine',
		posiłek: 'meal'
	};
	const kind = keys[event[1]];
	const value = Number(event[3]);
	if (!event[3]) return { observed_at, kind };
	if (!value || value > 1440) return null;
	const date = new Date(observed_at);
	return { observed_at, kind, ended_at: localTime(new Date(date.getTime() + value * 60000)) };
}

function unambiguousTime(local: string) {
	const date = new Date(local);
	if (!Number.isFinite(date.getTime()) || localTime(date).slice(0, 16) !== local) return null;
	const tomorrow = new Date(date.getTime() + 86400000);
	const shift = tomorrow.getTimezoneOffset() - date.getTimezoneOffset();
	if (shift > 0 && localTime(new Date(date.getTime() + shift * 60000)).slice(0, 16) === local)
		return null;
	return localTime(date);
}

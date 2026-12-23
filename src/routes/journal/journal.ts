export const scales: Record<string, string> = {
	morning_rest: 'Morning rest',
	energy: 'Energy',
	mood: 'Mood',
	sleepiness: 'Sleepiness',
	interest: 'Interest',
	focus: 'Focus',
	initiation_difficulty: 'Difficulty getting started',
	pleasure: 'Pleasure',
	overload: 'Overload',
	day_rating: 'Day rating',
	libido: 'Libido'
};
export const kinds: Record<string, string> = {
	check_in: 'Check-in',
	energy: 'Energy',
	focus: 'Focus',
	nap: 'Nap',
	caffeine: 'Caffeine',
	meal: 'Meal',
	supplement: 'Supplement taken',
	supplement_missed: 'Supplement missed',
	symptom: 'Symptom',
	sensory_load: 'Sensory load',
	hobby: 'Hobby'
};
export const units: Record<string, string[]> = {
	caffeine: ['mg', 'ml'],
	meal: ['g', 'kcal'],
	supplement: ['dose', 'mg']
};

export interface Consent {
	source: string;
	purpose: string;
	granted: boolean;
	revision: number;
}
export interface Entry {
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
	scores?: Record<string, number>;
	activity?: string;
	intensity?: number;
	recovery?: number;
	amount?: number;
	unit?: string;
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

export function minutes(entry: Entry) {
	if (!entry.ended_at) return undefined;
	// Date.parse truncates sub-millisecond precision accepted by the API.
	const remainder = (stamp: string) =>
		Number((stamp.match(/\.(\d+)/)?.[1] ?? '').padEnd(6, '0').slice(3));
	const ms = Date.parse(entry.ended_at) - Date.parse(entry.observed_at);
	return (ms * 1000 + remainder(entry.ended_at) - remainder(entry.observed_at)) / 60000000;
}

// Accept one complete observation. Never guess which of several times or events was intended.
export function propose(text: string, day: string): Partial<Entry> | null {
	const phrase = text.toLocaleLowerCase('pl').trim().replace(/\s+/g, ' ');
	const rating =
		/^(energia|nastrój|skupienie|senność) ([1-5])(?:\/5)? (?:o )?(\d{1,2}:\d{2})$/.exec(phrase);
	const event =
		/^(drzemka|hobby|skupienie|kawa|posiłek) (?:o )?(\d{1,2}:\d{2})(?: (?:przez )?(\d{1,4}) (min|minut|minuty|mg|ml))?$/.exec(
			phrase
		);
	const clock = rating?.[3] ?? event?.[2];
	if (!clock) return null;
	const local = day + 'T' + clock.padStart(5, '0');
	const date = new Date(local);
	if (!Number.isFinite(date.getTime()) || localTime(date).slice(0, 16) !== local) return null;
	const tomorrow = new Date(date.getTime() + 86400000);
	const shift = tomorrow.getTimezoneOffset() - date.getTimezoneOffset();
	if (shift > 0 && localTime(new Date(date.getTime() + shift * 60000)).slice(0, 16) === local)
		return null;
	const observed_at = localTime(date);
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
	if (!value) return null;
	if (event[4] === 'mg' || event[4] === 'ml')
		return kind === 'caffeine' ? { observed_at, kind, amount: value, unit: event[4] } : null;
	if (value > 1440) return null;
	return { observed_at, kind, ended_at: localTime(new Date(date.getTime() + value * 60000)) };
}

import { tr } from './i18n';

export interface Client {
	id: number;
	account_id: number;
	scopes: Record<string, number>;
	created_at: string;
	expires_at: string;
	last_sync: string | null;
	revoked_at: string | null;
	cursor: number;
	healthkit?: Record<string, { cursor: number; last_sync: string }>;
}

/** What a paired device may send. The server accepts no other purpose. */
const uploads = new Set([
	'journal',
	'calendar',
	'work',
	'reading',
	'photography',
	'music',
	'nutrition',
	'movies',
	'pressure',
	'healthkit_steps',
	'healthkit_sleep',
	'healthkit_resting_heart_rate',
	'healthkit_weight',
	'healthkit_blood_pressure'
]);

/** Names what a device sends, in the reader's language. */
export function purposeName(purpose: string): string {
	const names: Record<string, string> = {
		journal: tr('Wpisy w dzienniku', 'Journal entries'),
		calendar: tr('Kalendarz Google', 'Google Calendar'),
		work: tr('Praca i hobby przy komputerze', 'Work and hobbies on the computer'),
		reading: tr('Czytanie', 'Reading'),
		photography: 'Lightroom',
		music: 'Apple Music',
		nutrition: tr('Dieta', 'Diet'),
		movies: tr('Filmy z Jellyfin', 'Jellyfin films'),
		pressure: tr('Ciśnieniomierz', 'Blood pressure monitor'),
		healthkit_steps: tr('Kroki', 'Steps'),
		healthkit_sleep: tr('Sen', 'Sleep'),
		healthkit_resting_heart_rate: tr('Tętno spoczynkowe', 'Resting heart rate'),
		healthkit_weight: tr('Masa ciała', 'Weight'),
		healthkit_blood_pressure: tr('Ciśnienie', 'Blood pressure')
	};
	return names[purpose] ?? purpose;
}

export function isHealthKit(key: string) {
	return key.startsWith('healthkit_') && uploads.has(key);
}

export interface Grant {
	source: string;
	purpose: string;
	granted: boolean;
	revision: number;
}

export function enabledScopes(consents: Grant[]) {
	return Object.fromEntries(
		consents
			.filter(
				(c) =>
					c.granted &&
					uploads.has(c.purpose) &&
					c.source === (c.purpose === 'journal' ? 'doctorine' : 'device')
			)
			.map((c) => [c.purpose, c.revision])
	);
}

export type ClientStatus = 'paired' | 'expired' | 'revoked';

export function clientStatus(client: Client, now: number): ClientStatus {
	if (client.revoked_at) return 'revoked';
	if (Date.parse(client.expires_at) <= now) return 'expired';
	return 'paired';
}

/** The last upload of any kind. HealthKit types keep their own times. */
export function lastSync(client: Client): string | null {
	const times = [
		client.last_sync,
		...Object.values(client.healthkit ?? {}).map((stream) => stream.last_sync)
	].filter((time) => time !== null);
	return times.toSorted((a, b) => Date.parse(a) - Date.parse(b)).at(-1) ?? null;
}

/** The purposes whose consent changed after pairing, so the server refuses their uploads. */
export function staleScopes(client: Client, scopes: Record<string, number> | null): string[] {
	if (!scopes) return [];
	return Object.entries(client.scopes)
		.filter(([key, revision]) => scopes[key] !== revision)
		.map(([key]) => key);
}

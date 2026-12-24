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

export const purposes: Record<string, string> = {
	journal: 'Structured journal entries',
	calendar: 'Google Calendar totals',
	work: 'Work and hobby totals',
	reading: 'Reading totals',
	photography: 'Lightroom totals',
	music: 'Apple Music totals',
	nutrition: 'Dietary totals',
	movies: 'Jellyfin movie totals',
	pressure: 'Blood pressure and associated pulse',
	healthkit_steps: 'HealthKit · Steps',
	healthkit_sleep: 'HealthKit · Time asleep',
	healthkit_resting_heart_rate: 'HealthKit · Resting heart rate',
	healthkit_weight: 'HealthKit · Body mass',
	healthkit_blood_pressure: 'HealthKit · Blood pressure pairs'
};

export function isHealthKit(key: string) {
	return key.startsWith('healthkit_') && Object.hasOwn(purposes, key);
}

interface Grant {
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
					Object.hasOwn(purposes, c.purpose) &&
					c.source === (c.purpose === 'journal' ? 'doctorine' : 'device')
			)
			.map((c) => [c.purpose, c.revision])
	);
}

export function clientStatus(client: Client, now: number) {
	if (client.revoked_at) return 'Revoked';
	if (Date.parse(client.expires_at) <= now) return 'Expired';
	return 'Paired';
}

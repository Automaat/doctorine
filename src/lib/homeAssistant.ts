import { api } from '$lib/apiClient';
import { tr } from './i18n';

export interface Night {
	day: string;
	room_id: string;
	start: string;
	end: string;
	fallback: boolean;
	sleep_source_id?: string;
	sleep_profile?: string;
	sleep_sample_id?: string;
	duration_seconds: number;
	covered_seconds: number;
	average_ppm: number | null;
	peak_ppm: number | null;
}

export interface Connection {
	context?: boolean;
	available: boolean;
	saved: boolean;
	connected: boolean;
	rooms: string[];
	room_id: string;
	today: string;
	timezone: string;
	health: { state: 'ok' | 'missing' | 'denied' | 'failed'; checked_at: string } | null;
}

export const homeAssistant = '/api/home-assistant';

export function loadNights(from: string, to: string, fetch?: typeof globalThis.fetch) {
	return api.get<Night[]>(homeAssistant + '/nights', { query: { from, to }, fetch });
}

export function weekStart(to: string) {
	const day = new Date(to + 'T00:00:00Z');
	day.setUTCDate(day.getUTCDate() - 6);
	return day.toISOString().slice(0, 10);
}

/** Says what the last check of a room or a sensor found. */
export function historyState(state: 'ok' | 'missing' | 'denied' | 'failed'): string {
	return {
		ok: tr('Odczyty są aktualne', 'Readings are up to date'),
		missing: tr('Brakuje części odczytów', 'Some readings are missing'),
		denied: tr('Home Assistant odmówił dostępu', 'Home Assistant denied access'),
		failed: tr('Nie udało się pobrać odczytów', 'Readings could not load')
	}[state];
}

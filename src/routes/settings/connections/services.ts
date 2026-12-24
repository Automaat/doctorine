import {
	clientStatus,
	enabledScopes,
	lastSync,
	staleScopes,
	type Client,
	type Grant
} from '$lib/deviceSync';
import type { Connection as HealthExport } from '$lib/HealthExportSettings.svelte';
import { historyState, type Connection as HomeAssistant } from '$lib/homeAssistant';
import { tr } from '$lib/i18n';
import { recentTime } from '$lib/recent';
import type { Status as Withings } from '$lib/WithingsSettings.svelte';
import { delayed, type Sync } from '../../weekly/review';

/** One answer per source. Null means that source could not be checked. */
export interface Answers {
	clients: Client[] | null;
	consents: Grant[] | null;
	health: Sync[] | null;
	healthExport: HealthExport | null;
	withings: Withings | null;
	home: HomeAssistant | null;
}

export type State = 'connected' | 'disconnected' | 'attention';
/** `state` is null when the source could not be checked. */
export type Service = { href: string; name: string; state: State | null; note: string };
type Standing = { state: State; note?: string; last?: string | null };

export function stateName(state: State): string {
	return {
		connected: tr('Połączone', 'Connected'),
		disconnected: tr('Niepołączone', 'Not connected'),
		attention: tr('Wymaga uwagi', 'Needs attention')
	}[state];
}

export const garminSource = 'garmin-personal';

/** The newest successful check of any Garmin measurement. */
export function garminLast(syncs: Sync[]): Sync | undefined {
	return syncs
		.filter(({ last_success }) => last_success)
		.toSorted((a, b) => Date.parse(a.last_success!) - Date.parse(b.last_success!))
		.at(-1);
}

export function garminStanding(health: Sync[]): Standing {
	const syncs = health.filter(({ source_id }) => source_id === garminSource);
	if (!syncs.length) return { state: 'disconnected' };
	const last = garminLast(syncs);
	const at = last?.last_success;
	if (syncs.some(({ state }) => state === 'denied'))
		return {
			state: 'attention',
			note: tr('Garmin odmówił dostępu', 'Garmin denied access'),
			last: at
		};
	if (syncs.every(({ state }) => state === 'failed'))
		return { state: 'attention', note: tr('Synchronizacja się nie udaje', 'Sync is failing') };
	if (!syncs.some((sync) => sync.last_success && !delayed(sync)))
		return { state: 'attention', note: tr('Dane się spóźniają', 'Data is running late'), last: at };
	return { state: 'connected', last: at };
}

function clientsStanding(clients: Client[], consents: Grant[] | null, now: number): Standing {
	const paired = clients.filter((client) => clientStatus(client, now) === 'paired');
	if (!paired.length) {
		return clients.some((client) => clientStatus(client, now) === 'expired')
			? { state: 'attention', note: tr('Klucz wygasł, połącz ponownie', 'Key expired, pair again') }
			: { state: 'disconnected' };
	}
	const last = paired
		.map(lastSync)
		.filter((time) => time !== null)
		.toSorted((a, b) => Date.parse(a) - Date.parse(b))
		.at(-1);
	const scopes = consents && enabledScopes(consents);
	if (paired.some((client) => staleScopes(client, scopes).length))
		return {
			state: 'attention',
			note: tr('Zgoda się zmieniła, połącz ponownie', 'Consent changed, pair again'),
			last
		};
	return { state: 'connected', last: last ?? null };
}

const onlyCalendar = (client: Client) => Object.keys(client.scopes).join() === 'calendar';

function healthExportStanding(settings: HealthExport, now: number): Standing {
	if (settings.active) return { state: 'connected', last: settings.last_sync };
	if (settings.expires_at && Date.parse(settings.expires_at) <= now)
		return {
			state: 'attention',
			note: tr('Klucz wygasł, utwórz nowy', 'Key expired, make a new one')
		};
	return { state: 'disconnected' };
}

function withingsStanding(status: Withings): Standing {
	if (!status.connected) return { state: 'disconnected' };
	const last = status.last_update ? new Date(status.last_update * 1000).toISOString() : null;
	if (status.denied)
		return {
			state: 'attention',
			note: tr('Withings odmówił dostępu', 'Withings denied access'),
			last
		};
	if (!status.available)
		return {
			state: 'attention',
			note: tr('Wyłączone na serwerze', 'Turned off on the server'),
			last
		};
	return { state: 'connected', last };
}

function homeStanding(connection: HomeAssistant): Standing {
	if (!connection.connected && !(connection.saved && !connection.available))
		return { state: 'disconnected' };
	const last = connection.health?.checked_at ?? null;
	if (!connection.available)
		return {
			state: 'attention',
			note: tr('Zmieniły się ustawienia serwera', 'Server settings changed'),
			last
		};
	if (connection.health && connection.health.state !== 'ok')
		return { state: 'attention', note: historyState(connection.health.state), last };
	return { state: 'connected', last };
}

/** Describes every device and service with one word for its state and one line about it. */
export function services(answers: Answers, now: number): Service[] {
	const { clients, consents, health, healthExport, withings, home } = answers;
	const describe = (href: string, name: string, brings: string, standing: Standing | null) => {
		if (!standing)
			return {
				href,
				name,
				state: null,
				note: tr('Nie udało się sprawdzić', 'Could not be checked')
			};
		if (standing.state === 'disconnected')
			return { href, name, state: standing.state, note: brings };
		const last =
			standing.last &&
			`${tr('Ostatnie dane', 'Latest data')} ${recentTime(standing.last, new Date(now))}`;
		const note = [standing.note, last].filter(Boolean).join('. ');
		return {
			href,
			name,
			state: standing.state,
			note: note || tr('Nie ma jeszcze danych', 'No data yet')
		};
	};
	return [
		describe(
			'/settings/connections/devices',
			tr('Telefon i komputer', 'Phone and computer'),
			tr('Dziennik, Zdrowie Apple i aplikacje na Macu', 'Journal, Apple Health and Mac apps'),
			clients && clientsStanding(clients, consents, now)
		),
		describe(
			'/settings/connections/garmin',
			'Garmin',
			tr(
				'Sen, tętno, kroki i treningi z zegarka',
				'Sleep, heart rate, steps and training from a watch'
			),
			health && garminStanding(health)
		),
		describe(
			'/settings/calendar',
			tr('Kalendarz Google', 'Google Calendar'),
			tr('Liczba spotkań, zajęty czas i dni wolne', 'Meetings, busy time and days off'),
			clients && clientsStanding(clients.filter(onlyCalendar), consents, now)
		),
		describe(
			'/settings/connections/health-export',
			'Health Auto Export',
			tr('Zdrowie Apple przez aplikację na iPhonie', 'Apple Health through an iPhone app'),
			healthExport && healthExportStanding(healthExport, now)
		),
		describe(
			'/settings/connections/withings',
			'Withings',
			tr('Ciśnienie z ciśnieniomierza Withings', 'Readings from a Withings blood pressure monitor'),
			withings && withingsStanding(withings)
		),
		describe(
			'/settings/connections/home-assistant',
			'Home Assistant',
			tr('CO₂ w sypialni i warunki w domu', 'Bedroom CO₂ and conditions at home'),
			home && homeStanding(home)
		)
	];
}

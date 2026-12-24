import { api } from '$lib/apiClient';
import type { Client, Grant } from '$lib/deviceSync';
import type { Connection as HealthExport } from '$lib/HealthExportSettings.svelte';
import { homeAssistant, type Connection as HomeAssistant } from '$lib/homeAssistant';
import type { Status as Withings } from '$lib/WithingsSettings.svelte';
import type { Sync } from '../../weekly/review';
import type { PageLoad } from './$types';

/** The last sync of each source reads in the browser's time zone. */
export const ssr = false;

export const load: PageLoad = async ({ fetch }) => {
	const check = <T>(path: string) => api.get<T>(path, { fetch }).catch(() => null);
	const [clients, consents, health, healthExport, withings, home] = await Promise.all([
		check<Client[]>('/api/sync/clients'),
		check<Grant[]>('/api/consents'),
		check<Sync[]>('/api/measurements/health'),
		check<HealthExport>('/api/health-export/settings'),
		check<Withings>('/api/withings'),
		check<HomeAssistant>(homeAssistant)
	]);
	return {
		answers: { clients, consents, health, healthExport, withings, home },
		now: Date.now()
	};
};

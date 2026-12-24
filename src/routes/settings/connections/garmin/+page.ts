import { api } from '$lib/apiClient';
import type { Sync } from '../../../weekly/review';
import { garminSource } from '../services';
import type { PageLoad } from './$types';

/** Sync times read in the browser's time zone. */
export const ssr = false;

export const load: PageLoad = async ({ fetch }) => {
	const health = await api.get<Sync[]>('/api/measurements/health', { fetch }).catch(() => null);
	return { syncs: health?.filter(({ source_id }) => source_id === garminSource) ?? null };
};

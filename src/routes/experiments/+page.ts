import { api } from '$lib/apiClient';
import type { Experiment } from '$lib/experiments';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => ({
	experiments: await api.get<Experiment[]>('/api/experiments', { fetch })
});

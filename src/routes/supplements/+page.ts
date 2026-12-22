import { api } from '$lib/apiClient';
import type { Supplement } from '$lib/types';
import type { Evidence } from '$lib/supplements';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	const [supplements, evidence] = await Promise.all([
		api.get<Supplement[]>('/api/supplements', { fetch }),
		api.get<Evidence[]>('/api/supplements/evidence', { fetch })
	]);
	return { supplements, evidence };
};

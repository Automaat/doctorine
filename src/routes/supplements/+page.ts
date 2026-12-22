import { api } from '$lib/apiClient';
import type { Supplement, TestOrder } from '$lib/types';
import type { Evidence } from '$lib/supplements';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	const [supplements, evidence, orders] = await Promise.all([
		api.get<Supplement[]>('/api/supplements', { fetch }),
		api.get<Evidence[]>('/api/supplements/evidence', { fetch }),
		api.get<TestOrder[]>('/api/test-orders', { fetch })
	]);
	return {
		supplements,
		evidence,
		reviews: orders.filter((o) => o.supplement_id).sort((a, b) => b.id - a.id)
	};
};

import { api } from '$lib/apiClient';
import type { DocumentRecord, TreatmentEvent } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	const [events, documents] = await Promise.all([
		api.get<TreatmentEvent[]>('/api/treatment-events', { fetch }),
		api.get<DocumentRecord[]>('/api/documents', { fetch })
	]);
	return { events, documents: documents.map(({ id, title }) => ({ id, title })) };
};

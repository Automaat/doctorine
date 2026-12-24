import { error } from '@sveltejs/kit';
import { api } from '$lib/apiClient';
import type { Examination } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	const examinations = await api.get<Examination[]>('/api/examinations', { fetch });
	const known = examinations.some(({ results }) =>
		results.some(({ test_key }) => test_key === params.key)
	);
	if (!known) error(404, 'Marker not found');
	return { examinations, key: params.key };
};

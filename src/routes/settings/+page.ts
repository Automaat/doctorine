import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

/** The server returns from Withings to this address, so the answer moves on to its own page. */
export const load: PageLoad = ({ url }) => {
	const outcome = url.searchParams.get('withings');
	if (outcome)
		redirect(307, `/settings/connections/withings?withings=${encodeURIComponent(outcome)}`);
};

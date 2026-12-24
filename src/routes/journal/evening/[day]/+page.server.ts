import { error } from '@sveltejs/kit';
import { validDate } from '$lib/server/evening';
import { eveningState } from '../../evening';
import type { Consent, Entry } from '../../journal';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, fetch, locals }) => {
	const { day } = params;
	if (!validDate(day)) error(404);
	if (!locals.user) error(401);
	const response = await fetch('/api/consents');
	if (!response.ok) error(503);
	const scopes: Consent[] = await response.json();
	const active = scopes.some(
		(c) => c.source === 'doctorine' && c.purpose === 'journal' && c.granted
	);
	if (!active) return { day, user: locals.user, summary: null };
	const entries = await fetch('/api/journal?from=' + day + '&to=' + day + '&history=true');
	if (!entries.ok) error(503);
	const history: Entry[] = await entries.json();
	return { day, user: locals.user, summary: eveningState(day, history) };
};

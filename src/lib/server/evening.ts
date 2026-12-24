import type { Cookies } from '@sveltejs/kit';
import { env } from '$env/dynamic/private';

export function validDate(day: string) {
	if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || day.startsWith('0000')) return false;
	const date = new Date(day + 'T00:00:00Z');
	return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === day;
}

const key = 'doctorine_evening';
export function rememberEvening(cookies: Cookies, path: string) {
	const day = /^\/journal\/evening\/([\d-]+)$/.exec(path)?.[1];
	if (day && validDate(day))
		cookies.set(key, day, {
			path: '/',
			maxAge: 900,
			httpOnly: true,
			sameSite: 'lax',
			secure: env.DOCTORINE_COOKIE_SECURE === 'true'
		});
}

// Only a date can cross the login boundary. Never redirect to a supplied URL.
export function takeEvening(cookies: Cookies) {
	const day = cookies.get(key);
	if (day) cookies.delete(key, { path: '/' });
	return day && validDate(day) ? '/journal/evening/' + day : undefined;
}

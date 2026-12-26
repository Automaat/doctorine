import type { Cookies } from '@sveltejs/kit';
import { env } from '$env/dynamic/private';

export function validDate(day: string) {
	if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || day.startsWith('0000')) return false;
	const date = new Date(day + 'T00:00:00Z');
	return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === day;
}

const key = 'doctorine_evening';
export function rememberReminder(cookies: Cookies, path: string) {
	const day =
		path === '/weekly/summary' ? 'weekly' : /^\/journal\/evening\/([\d-]+)$/.exec(path)?.[1];
	if (day && (day === 'weekly' || validDate(day)))
		cookies.set(key, day, {
			path: '/',
			maxAge: 900,
			httpOnly: true,
			sameSite: 'lax',
			secure: env.DOCTORINE_COOKIE_SECURE === 'true'
		});
}

// Allow only a calendar date or the fixed weekly destination. Never redirect to a supplied URL.
export function takeReminder(cookies: Cookies) {
	const day = cookies.get(key);
	if (day) cookies.delete(key, { path: '/' });
	if (day === 'weekly') return '/weekly/summary';
	return day && validDate(day) ? '/journal/evening/' + day : undefined;
}

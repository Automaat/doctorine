import { rememberReminder, takeReminder } from '$lib/server/evening';
import { error, redirect, type Handle, type HandleFetch } from '@sveltejs/kit';
import { env } from '$env/dynamic/public';
import { env as privateEnv } from '$env/dynamic/private';
import { localeCookie, parseLocale } from '$lib/i18n';

interface SessionUser {
	id: number;
	username: string;
	name: string;
	isAdmin: boolean;
}

function backendBase(): string {
	return privateEnv.API_PROXY_TARGET || env.PUBLIC_API_URL || 'http://localhost:8000';
}

type AuthResult =
	{ status: 'ok'; user: SessionUser } | { status: 'invalid' | 'forbidden' | 'error' };

// resolveUser verifies the opaque session token against the backend instead of
// trusting client-decoded claims. It distinguishes a definitively invalid
// session (revoked/expired -> 401) from a transient backend failure so a blip
// does not discard an otherwise valid cookie.
async function resolveUser(token: string): Promise<AuthResult> {
	let response: Response;
	try {
		response = await fetch(`${backendBase()}/api/auth/me`, {
			headers: { authorization: `Bearer ${token}` }
		});
	} catch {
		return { status: 'error' };
	}
	if (response.status === 401) return { status: 'invalid' };
	if (response.status === 403) return { status: 'forbidden' };
	if (!response.ok) return { status: 'error' };
	try {
		const data = (await response.json()) as {
			id?: unknown;
			username?: unknown;
			display_name?: unknown;
			is_admin?: unknown;
		};
		if (typeof data.id !== 'number' || typeof data.username !== 'string' || data.username === '')
			return { status: 'error' };
		if (typeof data.is_admin !== 'boolean') return { status: 'error' };
		const name =
			typeof data.display_name === 'string' && data.display_name !== ''
				? data.display_name
				: data.username;
		return {
			status: 'ok',
			user: { id: data.id, username: data.username, name, isAdmin: data.is_admin }
		};
	} catch {
		return { status: 'error' };
	}
}

const publicApiPaths = new Set([
	'/api/auth/login',
	'/api/auth/logout',
	'/api/auth/oidc/status',
	'/api/auth/oidc/login',
	'/api/auth/oidc/callback'
]);

export const handle: Handle = async ({ event, resolve }) => {
	const { pathname } = event.url;
	const isAsset = pathname.startsWith('/_app/') || /\.\w+$/.test(pathname);
	const token = event.cookies.get('doctorine_token');
	const auth = token && !isAsset ? await resolveUser(token) : null;
	const user = auth?.status === 'ok' ? auth.user : null;
	event.locals.user = user;
	event.locals.locale = parseLocale(event.cookies.get(localeCookie));
	const render = () =>
		resolve(event, {
			transformPageChunk: ({ html }) => html.replace('%lang%', event.locals.locale)
		});

	// This header can only restrict a request. The session determines the owner.
	const assistantOwner =
		(pathname === '/api/journal' && event.request.method === 'POST') ||
		(pathname === '/api/experiments/presets' && event.request.method === 'GET')
			? event.request.headers.get('x-doctorine-assistant-owner')
			: null;
	if (assistantOwner !== null) {
		if (auth?.status === 'forbidden' || (user && assistantOwner !== String(user.id))) {
			return Response.json({ detail: 'Access denied' }, { status: 403 });
		}
	}

	if (user) {
		if (pathname === '/' && event.request.method === 'GET') {
			const reminder = takeReminder(event.cookies);
			if (reminder) redirect(303, reminder);
		}
		const response = await render();
		response.headers.set('cache-control', 'private, no-store');
		return response;
	}

	// Only discard the cookie when the backend says the session is invalid;
	// keep it on a transient backend error so users are not logged out by a blip.
	// The OIDC callback sets a fresh session cookie itself; a delete appended
	// here would land after it and log the user straight back out.
	const isOIDCCallback = pathname === '/api/auth/oidc/callback';
	if (token && !isAsset && !isOIDCCallback && auth?.status === 'invalid') {
		event.cookies.delete('doctorine_token', { path: '/' });
	}

	const isLogin = pathname === '/login';
	if (isAsset || isLogin || publicApiPaths.has(pathname)) return render();

	if (pathname.startsWith('/api/')) {
		// A service may authenticate with a personal access token via a Bearer
		// Authorization header instead of the browser session cookie. Let those
		// requests through to the proxy; the backend is the authority on whether
		// the bearer token is valid. Only Bearer credentials pass — the backend
		// ignores other schemes, so they should not widen the proxy surface.
		const authHeader = event.request.headers.get('authorization') ?? '';
		if (assistantOwner === null && /^bearer\s+\S/i.test(authHeader)) return resolve(event);
		if (auth?.status === 'error') {
			return Response.json({ detail: 'Session check unavailable' }, { status: 503 });
		}
		return new Response(JSON.stringify({ detail: 'Not authenticated' }), {
			status: 401,
			headers: { 'content-type': 'application/json' }
		});
	}
	if (auth?.status === 'error') {
		error(
			503,
			event.locals.locale === 'pl'
				? 'Nie można teraz sprawdzić sesji. Odśwież stronę za chwilę.'
				: 'We can’t check your session right now. Refresh the page in a moment.'
		);
	}
	if (event.request.method === 'GET') rememberReminder(event.cookies, pathname);
	redirect(303, '/login');
};

export const handleFetch: HandleFetch = async ({ event, request, fetch }) => {
	const backend = env.PUBLIC_API_URL;
	if (backend && request.url.startsWith(backend)) {
		const token = event.cookies.get('doctorine_token');
		if (token) {
			request.headers.set('authorization', `Bearer ${token}`);
		}
	}
	return fetch(request);
};

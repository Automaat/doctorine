import { env } from '$env/dynamic/private';
import type { RequestHandler } from './$types';

function resolveDestination(url: URL, path: string) {
	const root = '/api/';
	if (!url.pathname.startsWith(root)) return null;
	try {
		const target = new URL(env.API_PROXY_TARGET ?? 'http://localhost:8000');
		if (
			!['http:', 'https:'].includes(target.protocol) ||
			target.username ||
			target.password ||
			target.search ||
			target.hash
		) {
			return null;
		}

		// Keep the encoded path and configured prefix intact. Classify only the URL we send.
		const prefix = target.pathname.replace(/\/+$/, '') + root;
		const expected = prefix + url.pathname.slice(root.length);
		target.pathname = expected;
		target.search = url.search;
		if (target.pathname !== expected) return null;

		const segments = target.pathname.slice(prefix.length).split('/').map(decodeURIComponent);
		// Each segment must have one interpretation, including after framework decoding.
		if (
			segments.some(
				(part) =>
					!part || part === '.' || part === '..' || /[\\/?#\p{Cc}]|%[0-9a-f]{2}/iu.test(part)
			)
		) {
			return null;
		}
		const route = segments.join('/');
		if (route !== path) return null;
		const healthKit = route === 'sync/healthkit/v1';
		return {
			target,
			phone: route.startsWith('health-export/'),
			device: healthKit || route === 'sync/v1' || route === 'sync/clients',
			healthKit
		};
	} catch {
		// Invalid target configuration or malformed path encoding.
		return null;
	}
}

const proxy: RequestHandler = async ({ request, params, cookies, url, fetch }) => {
	const destination = resolveDestination(url, params.path);
	if (!destination) return new Response('Invalid API destination', { status: 403 });
	const { target, phone, device, healthKit } = destination;
	// adapter-node can infer HTTPS from ORIGIN or its default even on a plain HTTP socket.
	if (
		(phone || device) &&
		request.method === 'POST' &&
		(url.protocol !== 'https:' ||
			env.PROTOCOL_HEADER?.toLowerCase() !== 'x-forwarded-proto' ||
			request.headers.get('x-forwarded-proto') !== 'https')
	) {
		return new Response(
			device ? 'Device sync requires HTTPS' : 'Health Auto Export requires HTTPS',
			{ status: 403 }
		);
	}
	const headers = new Headers();
	const forwarded = ['content-type', 'accept', 'cookie'];
	if (phone) forwarded.push('automation-aggregation', 'content-encoding');
	if (healthKit) forwarded.push('content-encoding');
	for (const name of forwarded) {
		const value = request.headers.get(name);
		if (value) headers.set(name, value);
	}
	// Browser sessions authenticate via the cookie; service integrations send a
	// personal access token in the Authorization header. The cookie wins when
	// both are present.
	const token = cookies.get('doctorine_token');
	const inboundAuth = request.headers.get('authorization');
	if (token) {
		headers.set('authorization', `Bearer ${token}`);
	} else if (inboundAuth) {
		headers.set('authorization', inboundAuth);
	}

	// Redirects (OIDC login/callback) must reach the browser, not be followed here.
	const init: RequestInit = { method: request.method, headers, redirect: 'manual' };
	if (request.method !== 'GET' && request.method !== 'HEAD') {
		init.body = await request.arrayBuffer();
	}

	const upstream = await fetch(target, init);

	const responseHeaders = new Headers();
	for (const name of [
		'content-type',
		'content-disposition',
		'content-length',
		'location',
		'cache-control',
		'referrer-policy'
	]) {
		const value = upstream.headers.get(name);
		if (value) responseHeaders.set(name, value);
	}
	for (const cookie of upstream.headers.getSetCookie()) {
		responseHeaders.append('set-cookie', cookie);
	}
	return new Response(upstream.body, {
		status: upstream.status,
		headers: responseHeaders
	});
};

export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const PATCH = proxy;
export const DELETE = proxy;

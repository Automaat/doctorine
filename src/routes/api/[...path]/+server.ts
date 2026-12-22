import { env } from '$env/dynamic/private';
import type { RequestHandler } from './$types';

function backendURL(path: string, search: string): string {
	const base = env.API_PROXY_TARGET ?? 'http://localhost:8000';
	return `${base}/api/${path}${search}`;
}

const proxy: RequestHandler = async ({ request, params, cookies, url, fetch }) => {
	const phone = params.path.startsWith('health-export/');
	// adapter-node can infer HTTPS from ORIGIN or its default even on a plain HTTP socket.
	if (
		phone &&
		request.method === 'POST' &&
		(url.protocol !== 'https:' ||
			env.PROTOCOL_HEADER?.toLowerCase() !== 'x-forwarded-proto' ||
			request.headers.get('x-forwarded-proto') !== 'https')
	) {
		return new Response('Health Auto Export requires HTTPS', { status: 403 });
	}
	const headers = new Headers();
	for (const name of ['content-type', 'accept', 'cookie']) {
		const value = request.headers.get(name);
		if (value) headers.set(name, value);
	}
	if (phone) {
		const grouping = request.headers.get('automation-aggregation');
		if (grouping) headers.set('automation-aggregation', grouping);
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

	const upstream = await fetch(backendURL(params.path, url.search), init);
	const body = await upstream.arrayBuffer();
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
	return new Response(body.byteLength > 0 ? body : null, {
		status: upstream.status,
		headers: responseHeaders
	});
};

export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const PATCH = proxy;
export const DELETE = proxy;

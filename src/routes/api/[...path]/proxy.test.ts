import { env } from '$env/dynamic/private';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('$env/dynamic/private', () => ({ env: { API_PROXY_TARGET: 'http://backend.test' } }));

import { GET, POST } from './+server';

afterEach(() => {
	delete env.PROTOCOL_HEADER;
	env.API_PROXY_TARGET = 'http://backend.test';
});

describe('protected upload transport', () => {
	const send = async (protocol: string, forwarded?: string, path = 'health-export/daily') => {
		const url = new URL(protocol + '://frontend.test/api/' + path);
		const request = new Request(url, {
			method: 'POST',
			headers: {
				...(forwarded && { 'x-forwarded-proto': forwarded }),
				authorization: 'Bearer dhae_synthetic',
				'automation-aggregation': 'days',
				'content-type': 'application/json'
			},
			body: '{}'
		});
		const fetch = vi
			.fn()
			.mockResolvedValue(
				new Response(null, { status: 204, headers: { 'cache-control': 'no-store' } })
			);
		const get = vi.fn();
		const res = await POST({
			request,
			url,
			params: { path },
			cookies: { get },
			fetch
		} as unknown as Parameters<typeof POST>[0]);
		return { res, fetch, get, request };
	};

	describe.each(['health-export/daily', 'sync/clients', 'sync/v1', 'sync/healthkit/v1'])(
		'transport for %s',
		(path) => {
			it('uses the configured prefix and only forwards grouping for phone exports', async () => {
				env.PROTOCOL_HEADER = 'x-forwarded-proto';
				env.API_PROXY_TARGET = 'http://backend.test/prefix/';
				const secure = await send('https', 'https', path);
				expect(secure.res.status).toBe(204);
				expect(forwardedAuth(secure.fetch)).toBe('Bearer dhae_synthetic');
				const [target, init] = secure.fetch.mock.calls[0] as [URL, RequestInit];
				expect(target.href).toBe('http://backend.test/prefix/api/' + path);
				expect(init.method).toBe('POST');
				expect(new Headers(init.headers).get('automation-aggregation')).toBe(
					path === 'health-export/daily' ? 'days' : null
				);
			});

			it.each([
				['https', undefined, false],
				['https', 'https', false],
				['https', undefined, true],
				['https', 'http', true],
				['https', 'https, http', true],
				['http', 'https', true]
			] as const)(
				'rejects origin %s, forwarded %s, proxy configured %s',
				async (protocol, value, configured) => {
					if (configured) env.PROTOCOL_HEADER = 'x-forwarded-proto';
					const { res, fetch, get, request } = await send(protocol, value, path);
					expect(res.status).toBe(403);
					expect(get).not.toHaveBeenCalled();
					expect(request.bodyUsed).toBe(false);
					expect(fetch).not.toHaveBeenCalled();
				}
			);
		}
	);

	it('preserves grouping and no-store behind the configured TLS proxy', async () => {
		env.PROTOCOL_HEADER = 'x-forwarded-proto';
		const secure = await send('https', 'https');
		expect(secure.res.status).toBe(204);
		expect(secure.res.headers.get('cache-control')).toBe('no-store');
		expect(forwardedAuth(secure.fetch)).toBe('Bearer dhae_synthetic');
		expect(new Headers(secure.fetch.mock.calls[0][1].headers).get('automation-aggregation')).toBe(
			'days'
		);
	});
});

function event(opts: { cookie?: string; authHeader?: string }) {
	const headers = new Headers();
	if (opts.authHeader) headers.set('authorization', opts.authHeader);
	const request = new Request('http://frontend.test/api/overview', { method: 'GET', headers });
	const fetchFn = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }));
	return {
		request,
		params: { path: 'overview' },
		cookies: { get: () => opts.cookie },
		url: new URL(request.url),
		fetch: fetchFn
	};
}

function forwardedAuth(fetchFn: ReturnType<typeof vi.fn>): string | null {
	const init = fetchFn.mock.calls[0][1] as RequestInit;
	return new Headers(init.headers).get('authorization');
}

describe('api proxy destination', () => {
	it('refuses an empty route even when the framework parameters match', async () => {
		const e = event({});
		e.url.pathname = '/api/';
		e.params.path = '';
		e.request = new Request(e.url);
		const res = await GET(e as unknown as Parameters<typeof GET>[0]);
		expect(res.status).toBe(403);
		expect(e.fetch).not.toHaveBeenCalled();
	});

	it.each(['/settings', '/api/history/query'])(
		'refuses %s for the overview route before reading credentials or body',
		async (pathname) => {
			const e = event({});
			e.url.pathname = pathname;
			e.request = new Request(e.url, { method: 'POST', body: '{}' });
			const get = vi.spyOn(e.cookies, 'get');
			const res = await POST(e as unknown as Parameters<typeof POST>[0]);
			expect(res.status).toBe(403);
			expect(get).not.toHaveBeenCalled();
			expect(e.request.bodyUsed).toBe(false);
			expect(e.fetch).not.toHaveBeenCalled();
		}
	);

	it('preserves ordinary encoded segments and query strings under a configured prefix', async () => {
		env.API_PROXY_TARGET = 'http://backend.test/service';
		const e = event({});
		const label = 'daily notes – 50%';
		const path = '/api/documents/' + encodeURIComponent(label) + '?tag=a+b&tag=b%20c';
		e.url = new URL(path, e.url);
		e.params.path = 'documents/' + label;
		e.request = new Request(e.url);
		await GET(e as unknown as Parameters<typeof GET>[0]);
		const [target, init] = e.fetch.mock.calls[0] as [URL, RequestInit];
		expect(target.href).toBe('http://backend.test/service' + path);
		expect(init.method).toBe('GET');
		expect(init.redirect).toBe('manual');
	});
});

describe('api proxy authorization forwarding', () => {
	it('preserves the no-store policy on private history answers', async () => {
		const e = event({ cookie: 'synthetic' });
		e.params.path = 'history/query';
		e.request = new Request('http://frontend.test/api/history/query', {
			method: 'POST',
			body: JSON.stringify({ question: 'events' })
		});
		e.url = new URL(e.request.url);
		e.fetch.mockResolvedValueOnce(
			new Response('{}', { headers: { 'cache-control': 'private, no-store' } })
		);
		const res = await POST(e as unknown as Parameters<typeof POST>[0]);
		expect(res.headers.get('cache-control')).toBe('private, no-store');
	});

	it('forwards the session cookie as a bearer token', async () => {
		const e = event({ cookie: 'sess-token', authHeader: 'Bearer dpat_inbound' });
		await GET(e as unknown as Parameters<typeof GET>[0]);
		expect(forwardedAuth(e.fetch)).toBe('Bearer sess-token');
	});

	it('forwards an inbound bearer token when there is no cookie', async () => {
		const e = event({ authHeader: 'Bearer dpat_inbound' });
		await GET(e as unknown as Parameters<typeof GET>[0]);
		expect(forwardedAuth(e.fetch)).toBe('Bearer dpat_inbound');
	});

	it('sends no authorization when neither is present', async () => {
		const e = event({});
		await GET(e as unknown as Parameters<typeof GET>[0]);
		expect(forwardedAuth(e.fetch)).toBeNull();
	});
});

function oidcEvent(path: string, upstream: Response, cookieHeader?: string) {
	const headers = new Headers();
	if (cookieHeader) headers.set('cookie', cookieHeader);
	const request = new Request(`http://frontend.test/api/${path}?code=abc&state=xyz`, {
		method: 'GET',
		headers
	});
	return {
		request,
		params: { path },
		cookies: { get: () => undefined },
		url: new URL(request.url),
		fetch: vi.fn().mockResolvedValue(upstream)
	};
}

describe('api proxy redirect and cookie passthrough', () => {
	it('keeps Withings callback parameters out of referrers and caches', async () => {
		const e = oidcEvent(
			'withings/callback',
			new Response(null, {
				status: 303,
				headers: {
					location: '/settings?withings=connected',
					'referrer-policy': 'no-referrer',
					'cache-control': 'no-store'
				}
			})
		);
		const res = await GET(e as unknown as Parameters<typeof GET>[0]);
		expect(res.status).toBe(303);
		expect(res.headers.get('location')).toBe('/settings?withings=connected');
		expect(res.headers.get('referrer-policy')).toBe('no-referrer');
		expect(res.headers.get('cache-control')).toBe('no-store');
	});

	it('does not follow redirects and forwards the inbound cookie header', async () => {
		const e = oidcEvent(
			'auth/oidc/callback',
			new Response(null, { status: 302, headers: { location: '/' } }),
			'doctorine_oidc_state=signed.value; other=1'
		);
		await GET(e as unknown as Parameters<typeof GET>[0]);
		const [target, init] = e.fetch.mock.calls[0] as [URL, RequestInit];
		expect(target.href).toBe('http://backend.test/api/auth/oidc/callback?code=abc&state=xyz');
		expect(init.redirect).toBe('manual');
		expect(new Headers(init.headers).get('cookie')).toBe(
			'doctorine_oidc_state=signed.value; other=1'
		);
	});

	it('passes a 302 with its Location and every Set-Cookie through unchanged', async () => {
		const upstreamHeaders = new Headers({ location: '/' });
		const session = 'doctorine_token=sess; Path=/; HttpOnly; Secure; SameSite=Lax';
		const clearState =
			'doctorine_oidc_state=; Path=/api/auth/oidc; Max-Age=0; HttpOnly; Secure; SameSite=Lax';
		upstreamHeaders.append('set-cookie', clearState);
		upstreamHeaders.append('set-cookie', session);
		const e = oidcEvent(
			'auth/oidc/callback',
			new Response(null, { status: 302, headers: upstreamHeaders })
		);

		const res = await GET(e as unknown as Parameters<typeof GET>[0]);

		expect(res.status).toBe(302);
		expect(res.headers.get('location')).toBe('/');
		expect(res.headers.getSetCookie()).toEqual([clearState, session]);
	});

	it('passes an absolute provider redirect through for the login start', async () => {
		const authorize = 'https://auth.example.test/api/oidc/authorization?client_id=doctorine';
		const upstreamHeaders = new Headers({ location: authorize });
		upstreamHeaders.append(
			'set-cookie',
			'doctorine_oidc_state=v.s; Path=/api/auth/oidc; Max-Age=600; HttpOnly; SameSite=Lax'
		);
		const e = oidcEvent(
			'auth/oidc/login',
			new Response(null, { status: 302, headers: upstreamHeaders })
		);

		const res = await GET(e as unknown as Parameters<typeof GET>[0]);

		expect(res.status).toBe(302);
		expect(res.headers.get('location')).toBe(authorize);
		expect(res.headers.getSetCookie()).toHaveLength(1);
	});
});

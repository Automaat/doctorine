import { env } from '$env/dynamic/private';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('$env/dynamic/private', () => ({ env: { API_PROXY_TARGET: 'http://backend.test' } }));

import { GET, POST } from './+server';

describe('phone export transport', () => {
	afterEach(() => {
		delete env.PROTOCOL_HEADER;
	});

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
		const res = await POST({
			request,
			url,
			params: { path },
			cookies: { get: () => undefined },
			fetch
		} as unknown as Parameters<typeof POST>[0]);
		return { res, fetch };
	};

	it.each(['sync/clients', 'sync/v1', 'sync/healthkit/v1'])(
		'requires the trusted HTTPS proxy for %s',
		async (path) => {
			const insecure = await send('https', undefined, path);
			expect(insecure.res.status).toBe(403);
			expect(insecure.fetch).not.toHaveBeenCalled();
			env.PROTOCOL_HEADER = 'x-forwarded-proto';
			const secure = await send('https', 'https', path);
			expect(secure.res.status).toBe(204);
			expect(forwardedAuth(secure.fetch)).toBe('Bearer dhae_synthetic');
		}
	);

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
			const { res, fetch } = await send(protocol, value);
			expect(res.status).toBe(403);
			expect(fetch).not.toHaveBeenCalled();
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
		url: { search: '' },
		fetch: fetchFn
	};
}

function forwardedAuth(fetchFn: ReturnType<typeof vi.fn>): string | null {
	const init = fetchFn.mock.calls[0][1] as RequestInit;
	return new Headers(init.headers).get('authorization');
}

describe('api proxy authorization forwarding', () => {
	it('preserves the no-store policy on private history answers', async () => {
		const e = event({ cookie: 'synthetic' });
		e.params.path = 'history/query';
		e.request = new Request('http://frontend.test/api/history/query', {
			method: 'POST',
			body: JSON.stringify({ question: 'events' })
		});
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
	const request = new Request(`http://frontend.test/api/${path}`, { method: 'GET', headers });
	return {
		request,
		params: { path },
		cookies: { get: () => undefined },
		url: { search: '?code=abc&state=xyz' },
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
		const [target, init] = e.fetch.mock.calls[0] as [string, RequestInit];
		expect(target).toBe('http://backend.test/api/auth/oidc/callback?code=abc&state=xyz');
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

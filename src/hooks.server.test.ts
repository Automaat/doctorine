import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('$env/dynamic/public', () => ({ env: {} }));
vi.mock('$env/dynamic/private', () => ({ env: {} }));
vi.mock('@sveltejs/kit', () => ({
	error: (status: number, message: string) => {
		throw Object.assign(new Error(message), { status });
	},
	redirect: (status: number, location: string) => {
		throw new Error(`redirect ${status} ${location}`);
	}
}));

import { handle } from './hooks.server';

function apiEvent(opts: { cookie?: string; authHeader?: string }) {
	const headers = new Headers();
	if (opts.authHeader) headers.set('authorization', opts.authHeader);
	return {
		url: new URL('http://frontend.test/api/overview'),
		cookies: { get: () => opts.cookie, delete: vi.fn() },
		request: new Request('http://frontend.test/api/overview', { headers }),
		locals: {} as App.Locals
	};
}

describe('handle api auth gate', () => {
	it('passes a bearer-authenticated api request through to the proxy', async () => {
		const event = apiEvent({ authHeader: 'Bearer dpat_x' });
		const resolve = vi.fn().mockResolvedValue(new Response('proxied'));
		const res = await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
		expect(resolve).toHaveBeenCalledOnce();
		expect(await res.text()).toBe('proxied');
	});

	it('rejects an unauthenticated api request with 401', async () => {
		const event = apiEvent({});
		const resolve = vi.fn();
		const res = await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
		expect(resolve).not.toHaveBeenCalled();
		expect(res.status).toBe(401);
	});

	it('rejects a non-bearer authorization header with 401', async () => {
		const event = apiEvent({ authHeader: 'Basic Zm9vOmJhcg==' });
		const resolve = vi.fn();
		const res = await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
		expect(resolve).not.toHaveBeenCalled();
		expect(res.status).toBe(401);
	});
});

describe('assistant session checks', () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	const owner = { id: 8, username: 'test', is_admin: false };
	const presets = '/api/experiments/presets';
	async function send(path: string, method: string, expectedOwner?: string, authHeader?: string) {
		const event = apiEvent({ cookie: 'session', authHeader });
		event.url.pathname = path;
		event.request = new Request(event.url, { method, headers: event.request.headers });
		if (expectedOwner !== undefined)
			event.request.headers.set('x-doctorine-assistant-owner', expectedOwner);
		const resolve = vi.fn().mockResolvedValue(new Response('proxied'));
		const response = await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
		return { response, resolve, event };
	}

	it.each([
		['/api/journal', 'POST'],
		[presets, 'GET']
	])('retains the session without forwarding %s during an outage', async (path, method) => {
		for (const failure of ['disconnect', 'unavailable']) {
			vi.stubGlobal(
				'fetch',
				failure === 'disconnect'
					? vi.fn().mockRejectedValue(new Error('offline'))
					: vi.fn().mockResolvedValue(new Response(null, { status: 503 }))
			);
			const { response, resolve, event } = await send(path, method, '8');
			expect(response.status, failure).toBe(503);
			expect(resolve).not.toHaveBeenCalled();
			expect(event.cookies.delete).not.toHaveBeenCalled();
		}
	});

	it.each([401, 403])('preserves session denial %i even with a bearer header', async (status) => {
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status })));
		const { response, resolve, event } = await send(presets, 'GET', '8', 'Bearer service');
		expect(response.status).toBe(status);
		expect(resolve).not.toHaveBeenCalled();
		expect(event.cookies.delete).toHaveBeenCalledTimes(status === 401 ? 1 : 0);
	});

	it('blocks a stale view before the catalog can load another owner’s preferences', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn().mockImplementation(() => Response.json(owner))
		);
		const stale = await send(presets, 'GET', '9');
		expect(stale.response.status).toBe(403);
		expect(stale.resolve).not.toHaveBeenCalled();
		expect(stale.event.cookies.delete).not.toHaveBeenCalled();
		const current = await send(presets, 'GET', '8');
		expect(current.resolve).toHaveBeenCalledOnce();
		expect(current.event.locals.user?.id).toBe(8);
	});

	it('reports an outage for browser sessions and still passes service requests through', async () => {
		vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')));
		expect((await send(presets, 'GET')).response.status).toBe(503);
		expect((await send('/api/journal', 'GET', '8')).response.status).toBe(503);
		expect((await send('/api/overview', 'GET', '8')).response.status).toBe(503);
		expect(
			(await send(presets, 'GET', undefined, 'Bearer service')).resolve
		).toHaveBeenCalledOnce();
	});
});

describe('page session checks', () => {
	afterEach(() => vi.unstubAllGlobals());

	it.each([
		new Response(null, { status: 502 }),
		Response.json({}),
		Response.json({ id: 1, username: 'test' })
	])(
		'keeps the cookie and allows retry after an inconclusive session check (%#)',
		async (failure) => {
			const event = apiEvent({ cookie: 'session' });
			event.url.pathname = '/journal';
			const resolve = vi.fn().mockResolvedValue(new Response('journal'));
			vi.stubGlobal(
				'fetch',
				vi
					.fn()
					.mockResolvedValueOnce(failure)
					.mockResolvedValueOnce(Response.json({ id: 1, username: 'test', is_admin: false }))
			);
			const visit = () => handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
			await expect(visit()).rejects.toMatchObject({ status: 503 });
			expect(resolve).not.toHaveBeenCalled();
			expect(event.cookies.delete).not.toHaveBeenCalled();
			expect((await visit()).status).toBe(200);
			expect(event.locals.user?.id).toBe(1);
		}
	);

	it('still sends expired sessions to sign-in', async () => {
		const event = apiEvent({ cookie: 'expired' });
		event.url.pathname = '/journal';
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 401 })));
		await expect(
			handle({ event, resolve: vi.fn() } as unknown as Parameters<typeof handle>[0])
		).rejects.toThrow('redirect 303 /login');
		expect(event.cookies.delete).toHaveBeenCalledWith('doctorine_token', { path: '/' });
	});
});

describe('handle oidc endpoints', () => {
	function oidcEvent(path: string, cookie?: string) {
		const url = new URL(`http://frontend.test${path}`);
		return {
			url,
			cookies: { get: () => cookie, delete: vi.fn() },
			request: new Request(url),
			locals: {} as App.Locals
		};
	}

	it.each(['/api/auth/oidc/status', '/api/auth/oidc/login', '/api/auth/oidc/callback'])(
		'lets %s through without a session',
		async (path) => {
			const event = oidcEvent(path);
			const resolve = vi.fn().mockResolvedValue(new Response(null, { status: 302 }));
			const res = await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
			expect(resolve).toHaveBeenCalledOnce();
			expect(res.status).toBe(302);
		}
	);

	it('keeps a stale session cookie on the callback so the new session is not deleted', async () => {
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 401 })));
		try {
			const event = oidcEvent('/api/auth/oidc/callback', 'stale-token');
			const resolve = vi.fn().mockResolvedValue(new Response(null, { status: 302 }));
			await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
			expect(resolve).toHaveBeenCalledOnce();
			expect(event.cookies.delete).not.toHaveBeenCalled();

			const other = oidcEvent('/api/auth/oidc/status', 'stale-token');
			await handle({ event: other, resolve } as unknown as Parameters<typeof handle>[0]);
			expect(other.cookies.delete).toHaveBeenCalledWith('doctorine_token', { path: '/' });
		} finally {
			vi.unstubAllGlobals();
		}
	});
});

describe('evening reminder after sign-in', () => {
	afterEach(() => vi.unstubAllGlobals());
	it.each([
		['2026-03-01', '/journal/evening/2026-03-01'],
		['weekly', '/weekly/summary'],
		['weekly?owner=1', null],
		['2026-02-29', null],
		['//elsewhere.test', null]
	])(
		'allows only a local date or weekly summary on the authenticated landing page (%s)',
		async (value, target) => {
			vi.stubGlobal(
				'fetch',
				vi
					.fn()
					.mockImplementation(() => Response.json({ id: 9, username: 'test', is_admin: false }))
			);
			const event = apiEvent({ cookie: 'synthetic' });
			event.url.pathname = '/';
			const cookies = {
				get: (key: string) => (key === 'doctorine_evening' ? value : 'synthetic'),
				delete: vi.fn()
			};
			const resolve = vi.fn().mockResolvedValue(new Response('home'));
			const landing = handle({ event: { ...event, cookies }, resolve } as unknown as Parameters<
				typeof handle
			>[0]);
			if (target) await expect(landing).rejects.toThrow('redirect 303 ' + target);
			else expect((await landing).status).toBe(200);
			expect(cookies.delete).toHaveBeenCalledWith('doctorine_evening', { path: '/' });
		}
	);
});

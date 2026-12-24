// @vitest-environment node
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { buffer } from 'node:stream/consumers';
import { gzipSync } from 'node:zlib';
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';

const target = vi.hoisted(() => ({ base: '' }));
vi.mock('$env/dynamic/private', () => ({
	env: {
		PROTOCOL_HEADER: 'x-forwarded-proto',
		get API_PROXY_TARGET() {
			return target.base;
		}
	}
}));

import { GET, POST } from './+server';

let server: Server;
const payload = '{"data":{"metrics":[]}}';
const compressed = gzipSync(payload);

beforeAll(async () => {
	server = createServer(async (req, res) => {
		if (req.method === 'POST') {
			const body = await buffer(req);
			const encoding = req.headers['content-encoding'];
			if (req.url === '/api/history/query') {
				res.writeHead(!encoding && body.equals(compressed) ? 204 : 400);
				res.end();
			} else if (encoding === 'gzip' && body.equals(compressed)) {
				res.writeHead(415, { 'content-type': 'application/json', 'cache-control': 'no-store' });
				res.end(JSON.stringify({ detail: 'Send uncompressed JSON' }));
			} else {
				res.writeHead(!encoding && body.toString() === payload ? 204 : 422);
				res.end();
			}
			return;
		}
		res.setHeader('set-cookie', [
			'doctorine_oidc_state=; Path=/api/auth/oidc; Max-Age=0; HttpOnly',
			'doctorine_token=sess; Path=/; HttpOnly; SameSite=Lax'
		]);
		res.writeHead(req.headers.cookie === 'doctorine_oidc_state=signed' ? 302 : 400, {
			location: '/'
		});
		res.end();
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	target.base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(() => {
	server.close();
});

describe('api proxy against a real HTTP backend', () => {
	function post(path: string, gzip: boolean) {
		const url = new URL(`https://frontend.test/api/${path}`);
		const request = new Request(url, {
			method: 'POST',
			headers: {
				'x-forwarded-proto': 'https',
				authorization: 'Bearer dhae_synthetic',
				'content-type': 'application/json',
				...(gzip && { 'content-encoding': 'gzip' })
			},
			body: gzip ? compressed : payload
		});
		return POST({
			request,
			params: { path },
			cookies: { get: () => undefined },
			url,
			fetch
		} as unknown as Parameters<typeof POST>[0]);
	}

	it.each([
		'health-export/daily',
		'health-export/individual',
		'health-export/settings',
		'health-export/repair',
		'sync/healthkit/v1'
	])('preserves gzip bytes and the API error for %s', async (path) => {
		const res = await post(path, true);
		expect(res.status).toBe(415);
		expect(res.headers.get('cache-control')).toBe('no-store');
		expect(await res.json()).toEqual({ detail: 'Send uncompressed JSON' });
	});

	it.each(['health-export/daily', 'sync/healthkit/v1'])(
		'forwards uncompressed JSON unchanged for %s',
		async (path) => {
			expect((await post(path, false)).status).toBe(204);
		}
	);

	it('still omits Content-Encoding on unrelated routes', async () => {
		expect((await post('history/query', true)).status).toBe(204);
	});

	it('returns the backend 302 and both Set-Cookie headers instead of following', async () => {
		const request = new Request('http://frontend.test/api/auth/oidc/callback?code=c&state=s', {
			headers: { cookie: 'doctorine_oidc_state=signed' }
		});
		const res = await GET({
			request,
			params: { path: 'auth/oidc/callback' },
			cookies: { get: () => undefined },
			url: new URL(request.url),
			fetch
		} as unknown as Parameters<typeof GET>[0]);

		expect(res.status).toBe(302);
		expect(res.headers.get('location')).toBe('/');
		expect(res.headers.getSetCookie()).toEqual([
			'doctorine_oidc_state=; Path=/api/auth/oidc; Max-Age=0; HttpOnly',
			'doctorine_token=sess; Path=/; HttpOnly; SameSite=Lax'
		]);
	});
});

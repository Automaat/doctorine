import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import type { ComponentProps } from 'svelte';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { stubDialogs } from '$lib/testDialogs';

vi.mock('$app/forms', () => ({ enhance: () => ({ destroy: () => undefined }) }));
vi.mock('$env/dynamic/private', () => ({ env: {} }));

import LoginPage from './+page.svelte';
import { actions, load } from './+page.server';

beforeAll(stubDialogs);
afterEach(cleanup);

type LoginProps = ComponentProps<typeof LoginPage>;

function renderLogin(
	data: { oidcEnabled: boolean; oidcError: string | null },
	form: LoginProps['form'] = null
) {
	const props: LoginProps = { data: { user: null, ...data }, form };
	return render(LoginPage, { props });
}

describe('login page', () => {
	it('sends only the selected preference when starting Authelia sign-in', async () => {
		renderLogin({ oidcEnabled: true, oidcError: null });
		const button = screen.getByRole<HTMLButtonElement>('button', { name: 'Sign in with Authelia' });
		const checkbox = screen.getByRole<HTMLInputElement>('checkbox', {
			name: 'Remember me for 30 days'
		});
		const oidc = button.form!;
		expect(oidc.getAttribute('action')).toBe('/api/auth/oidc/login');
		expect(oidc.method).toBe('post');
		expect(oidc.hasAttribute('data-sveltekit-reload')).toBe(true);
		expect([...new FormData(oidc)]).toEqual([]);
		await fireEvent.click(checkbox);
		expect([...new FormData(oidc)]).toEqual([['remember_me', 'on']]);
		expect(new FormData(checkbox.form!).get('remember_me')).toBe('on');
		await fireEvent.click(checkbox);
		expect([...new FormData(oidc)]).toEqual([]);
	});

	it('hides the Authelia button when OIDC is disabled', () => {
		renderLogin({ oidcEnabled: false, oidcError: null });
		expect(screen.queryByRole('button', { name: 'Sign in with Authelia' })).toBeNull();
		expect(screen.getByRole('button', { name: 'Sign in' })).toBeTruthy();
	});

	it('shows the OIDC error message', () => {
		renderLogin({ oidcEnabled: true, oidcError: 'oidc_unavailable' });
		expect(screen.getByRole('alert').textContent).toContain('Authelia is unreachable right now.');
	});
});

describe('login page words', () => {
	it.each([
		['missing', /Podaj nazwę użytkownika i hasło/],
		['invalid', /Nieprawidłowa nazwa użytkownika lub hasło/],
		['unavailable', /Logowanie teraz nie działa/]
	])(
		'says in Polish why the server answered “%s”, before an older Authelia error',
		(error, words) => {
			document.documentElement.lang = 'pl';
			renderLogin({ oidcEnabled: false, oidcError: 'oidc_failed' }, { error, username: 'anna' });
			expect(screen.getByRole('alert').textContent).toMatch(words);
			expect(screen.getByLabelText<HTMLInputElement>(/Nazwa użytkownika/).value).toBe('anna');
			expect(screen.getByLabelText<HTMLInputElement>(/Hasło/).name).toBe('password');
			screen.getByRole('button', { name: 'Zaloguj się' });
			screen.getByRole('radio', { name: 'English' });
		}
	);
});

describe('login action', () => {
	async function submit(fields: Record<string, string>, answer?: Response) {
		const body = new FormData();
		for (const [key, value] of Object.entries(fields)) body.set(key, value);
		const cookies = { set: vi.fn(), get: vi.fn(), delete: vi.fn() };
		const fetchFn = vi.fn().mockResolvedValue(answer);
		const event = {
			request: { formData: () => Promise.resolve(body) },
			cookies,
			fetch: fetchFn
		} as unknown as Parameters<typeof actions.default>[0];
		const result = await Promise.resolve(actions.default(event)).catch((thrown) => thrown);
		return { result, cookies, fetchFn };
	}
	const fields = { username: ' anna ', password: 'synthetic' };

	it('answers with codes and never echoes the password', async () => {
		const empty = await submit({ username: 'anna', password: '' });
		expect(empty.result).toMatchObject({
			status: 400,
			data: { error: 'missing', username: 'anna' }
		});
		expect(empty.fetchFn).not.toHaveBeenCalled();
		const refused = await submit(fields, new Response('', { status: 401 }));
		expect(refused.result).toMatchObject({
			status: 401,
			data: { error: 'invalid', username: 'anna' }
		});
		const down = await submit(fields, new Response('', { status: 503 }));
		expect(down.result).toMatchObject({ status: 503, data: { error: 'unavailable' } });
		expect(JSON.stringify([refused.result, down.result])).not.toContain('synthetic');
		expect(refused.cookies.set).not.toHaveBeenCalled();
	});

	it.each([
		[{}, undefined, false],
		[{ remember_me: 'on' }, 30 * 24 * 60 * 60, true]
	])(
		'keeps the session cookie private and goes home, with %o',
		async (extra, maxAge, remember_me) => {
			const { result, cookies, fetchFn } = await submit(
				{ ...fields, ...extra },
				Response.json({ token: 'synthetic-session' })
			);
			expect(result).toMatchObject({ status: 303, location: '/' });
			expect(JSON.parse(fetchFn.mock.calls[0][1].body)).toEqual({
				username: 'anna',
				password: 'synthetic',
				remember_me
			});
			expect(cookies.set).toHaveBeenCalledExactlyOnceWith('doctorine_token', 'synthetic-session', {
				path: '/',
				httpOnly: true,
				sameSite: 'lax',
				secure: false,
				maxAge
			});
		}
	);
});

describe('login page load', () => {
	async function runLoad(search: string, status: Response | Error) {
		const fetchFn = vi.fn(() =>
			status instanceof Error ? Promise.reject(status) : Promise.resolve(status)
		);
		const result = await load({
			fetch: fetchFn,
			url: new URL(`http://frontend.test/login${search}`)
		} as unknown as Parameters<typeof load>[0]);
		return result as { oidcEnabled: boolean; oidcError: string | null };
	}

	it.each([
		['?error=oidc_no_user', 'oidc_no_user'],
		['?error=oidc_failed', 'oidc_failed'],
		['?error=oidc_unavailable', 'oidc_unavailable'],
		['?error=<script>', null]
	])('passes on %s only when it is a known code', async (search, expected) => {
		const result = await runLoad(search, Response.json({ enabled: true }));
		expect(result.oidcEnabled).toBe(true);
		expect(result.oidcError).toBe(expected);
	});

	it('reports OIDC disabled and no error by default', async () => {
		const result = await runLoad('', Response.json({ enabled: false }));
		expect(result).toEqual({ oidcEnabled: false, oidcError: null });
	});

	it('treats an unreachable backend as OIDC disabled', async () => {
		const result = await runLoad('', new Error('down'));
		expect(result.oidcEnabled).toBe(false);
	});
});

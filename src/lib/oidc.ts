import { tr } from './i18n';

export const OIDC_LOGIN_PATH = '/api/auth/oidc/login';

const errorCodes = ['oidc_failed', 'oidc_no_user', 'oidc_unavailable'];

/** Accepts a `/login?error=` code the OIDC callback sends and ignores anything else. */
export function oidcErrorCode(code: string | null): string | null {
	return code && errorCodes.includes(code) ? code : null;
}

/** Puts a callback error into words. Read it while rendering, in the reader's language. */
export function oidcErrorMessage(code: string | null): string | null {
	const messages: Record<string, string> = {
		oidc_failed: tr(
			'Logowanie przez Authelia się nie udało. Spróbuj ponownie albo użyj hasła.',
			'Authelia sign-in failed. Try again or log in with your password.'
		),
		oidc_no_user: tr(
			'Twoje konto Authelia nie jest połączone z żadnym kontem w Doctorine.',
			'Your Authelia account is not linked to a Doctorine user.'
		),
		oidc_unavailable: tr(
			'Authelia teraz nie odpowiada. Zaloguj się hasłem.',
			'Authelia is unreachable right now. Log in with your password instead.'
		)
	};
	const known = oidcErrorCode(code);
	return known ? messages[known] : null;
}

/** Asks the backend whether OIDC login is configured. Any failure means it is not. */
export async function fetchOIDCEnabled(fetchFn: typeof fetch): Promise<boolean> {
	try {
		const response = await fetchFn('/api/auth/oidc/status');
		if (!response.ok) return false;
		const data = (await response.json()) as { enabled?: unknown };
		return data.enabled === true;
	} catch {
		return false;
	}
}

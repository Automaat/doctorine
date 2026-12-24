import { api } from '$lib/apiClient';
import { formatDate } from '$lib/format';
import { tr } from '$lib/i18n';
import type { CreatedToken, PersonalToken, TokenScope } from '$lib/types';

export interface CreateTokenPayload {
	name: string;
	scope: TokenScope;
	expires_at: string | null;
}

export interface BuildResult {
	payload?: CreateTokenPayload;
	error?: string;
}

const SCOPES: TokenScope[] = ['full', 'read'];

/** Validates the form of a new API key into a request body. */
export function buildCreatePayload(form: FormData): BuildResult {
	const name = String(form.get('name') ?? '').trim();
	if (name === '') return { error: tr('Podaj nazwę', 'Name is required') };
	if (name.length > 120) return { error: tr('Nazwa jest za długa', 'Name is too long') };

	const rawScope = String(form.get('scope') ?? 'full').trim();
	if (!SCOPES.includes(rawScope as TokenScope))
		return { error: tr('Wybierz dostęp', 'Invalid scope') };

	const rawExpiry = String(form.get('expires_at') ?? '').trim();
	return {
		payload: {
			name,
			scope: rawScope as TokenScope,
			expires_at: rawExpiry === '' ? null : rawExpiry
		}
	};
}

export function createToken(
	payload: CreateTokenPayload,
	fetchFn?: typeof globalThis.fetch
): Promise<CreatedToken> {
	return api.post<CreatedToken>('/api/tokens', payload, { fetch: fetchFn });
}

export function revokeToken(id: number, fetchFn?: typeof globalThis.fetch): Promise<void> {
	return api.del(`/api/tokens/${id}`, { fetch: fetchFn });
}

export function scopeLabel(scope: string): string {
	return scope === 'read' ? tr('Tylko odczyt', 'Read-only') : tr('Pełny dostęp', 'Full access');
}

export function isExpired(token: PersonalToken, now: Date = new Date()): boolean {
	if (!token.expires_at) return false;
	const expiry = new Date(token.expires_at);
	if (Number.isNaN(expiry.getTime())) return false;
	return expiry.getTime() <= now.getTime();
}

/** Says how long an API key works, and whether it already stopped. */
export function expiryLabel(token: PersonalToken, now: Date = new Date()): string {
	if (!token.expires_at) return tr('Nie wygasa', 'Never expires');
	const date = formatDate(token.expires_at);
	return isExpired(token, now)
		? `${tr('Wygasł', 'Expired on')} ${date}`
		: `${tr('Ważny do', 'Valid until')} ${date}`;
}

export function lastUsedLabel(token: PersonalToken): string {
	return token.last_used_at
		? `${tr('Ostatnio użyty', 'Last used')} ${formatDate(token.last_used_at)}`
		: tr('Jeszcze nieużywany', 'Never used');
}

import { describe, it, expect } from 'vitest';
import { enabledScopes, clientStatus, type Client } from './deviceSync';

describe('device pairing', () => {
	it('offers only current, supported upload consents and preserves revisions', () => {
		const grant = { source: 'device', purpose: 'calendar', revision: 3, granted: true };
		expect(
			enabledScopes([
				grant,
				{ ...grant, source: 'doctorine', purpose: 'journal' },
				{ ...grant, source: 'telegram', purpose: 'journal', revision: 7 },
				{ ...grant, source: 'doctorine', purpose: 'sensitive' },
				{ ...grant, purpose: 'movies', granted: false },
				{ ...grant, purpose: 'pressure', revision: 5 },
				{ ...grant, source: 'doctorine', purpose: 'pressure', revision: 6 },
				{ ...grant, purpose: 'unknown' }
			])
		).toEqual({ calendar: 3, journal: 3, pressure: 5 });
	});
	it('shows revocation and expiry without relying on the last upload', () => {
		const client: Client = {
			id: 1,
			account_id: 1,
			scopes: { journal: 1 },
			created_at: '2026-01-01T00:00:00Z',
			expires_at: '2026-01-31T00:00:00Z',
			last_sync: null,
			revoked_at: null,
			cursor: 0
		};
		const expiry = Date.parse(client.expires_at);
		expect(clientStatus(client, expiry - 1)).toBe('Paired');
		expect(clientStatus(client, expiry)).toBe('Expired');
		expect(clientStatus({ ...client, revoked_at: client.created_at }, expiry)).toBe('Revoked');
	});
});

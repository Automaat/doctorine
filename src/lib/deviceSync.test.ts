import { describe, it, expect } from 'vitest';
import { enabledScopes, clientStatus, lastSync, staleScopes, type Client } from './deviceSync';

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
		expect(clientStatus(client, expiry - 1)).toBe('paired');
		expect(clientStatus(client, expiry)).toBe('expired');
		expect(clientStatus({ ...client, revoked_at: client.created_at }, expiry)).toBe('revoked');
	});
	it('takes the newest upload across the client and its HealthKit types', () => {
		const client = {
			last_sync: '2026-01-02T03:00:00Z',
			healthkit: {
				healthkit_steps: { cursor: 1, last_sync: '2026-01-04T03:00:00Z' },
				healthkit_sleep: { cursor: 1, last_sync: '2026-01-03T03:00:00Z' }
			}
		} as unknown as Client;
		expect(lastSync(client)).toBe('2026-01-04T03:00:00Z');
		expect(lastSync({ ...client, last_sync: null, healthkit: undefined })).toBeNull();
	});
	it('reports a changed or withdrawn consent, and nothing while consents are unknown', () => {
		const client = { scopes: { journal: 3, work: 7, music: 1 } } as unknown as Client;
		expect(staleScopes(client, { journal: 5, work: 7 })).toEqual(['journal', 'music']);
		expect(staleScopes(client, null)).toEqual([]);
	});
});

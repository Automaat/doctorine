import { beforeEach, describe, expect, it, vi } from 'vitest';

const get = vi.fn();
vi.mock('$lib/apiClient', () => ({ api: { get: (...args: unknown[]) => get(...args) } }));

import { load } from './+page';

const journal = { source: 'doctorine', purpose: 'journal', granted: true, revision: 1 };
let answers: Record<string, unknown>;

async function open() {
	return (await load({ fetch: vi.fn() } as unknown as Parameters<typeof load>[0])) as Exclude<
		Awaited<ReturnType<typeof load>>,
		void
	>;
}

beforeEach(() => {
	answers = {
		'/api/examinations': [{ id: 1 }],
		'/api/test-orders': [{ id: 2, status: 'requested' }],
		'/api/measurements/daily': [{ metric: 'sleep' }],
		'/api/measurements/health': [],
		'/api/consents': [],
		'/api/journal': []
	};
	get.mockReset();
	get.mockImplementation((path: string) =>
		answers[path] instanceof Error ? Promise.reject(answers[path]) : Promise.resolve(answers[path])
	);
});

describe('today page load', () => {
	it('reads exams, the open plan and the last 14 local days of measurements', async () => {
		const data = await open();
		expect(data.examinations).toEqual([{ id: 1 }]);
		expect(data.testOrders).toEqual([{ id: 2, status: 'requested' }]);
		expect(data.days).toHaveLength(14);
		expect(data.days.at(-1)).toBe(data.clock.today);
		expect(get).toHaveBeenCalledWith(
			'/api/measurements/daily',
			expect.objectContaining({
				query: expect.objectContaining({ from: data.days[0], to: data.clock.today })
			})
		);
	});

	it('keeps the page usable when devices or the journal cannot be read', async () => {
		answers['/api/measurements/daily'] = new Error('offline');
		answers['/api/measurements/health'] = new Error('offline');
		answers['/api/consents'] = new Error('forbidden');
		const data = await open();
		expect(data).toMatchObject({ daily: null, health: null, logged: null });
	});

	it('asks for a check-in only while the journal is on and today has no routine entry', async () => {
		expect((await open()).logged).toBeNull();
		expect(get).not.toHaveBeenCalledWith('/api/journal', expect.anything());

		answers['/api/consents'] = [journal];
		expect((await open()).logged).toBe(false);

		answers['/api/journal'] = [{ provenance: 'routine', withdrawn: true }];
		expect((await open()).logged).toBe(false);

		answers['/api/journal'] = [{ provenance: 'routine' }];
		expect((await open()).logged).toBe(true);
	});
});

import { describe, expect, it } from 'vitest';
import { recentTime, zoneName } from './recent';

const now = new Date(2026, 11, 24, 9, 30);

describe('recentTime', () => {
	it('names today and yesterday by the local day and older days by their date', () => {
		expect(recentTime(new Date(2026, 11, 24, 8, 13).toISOString(), now)).toBe('today, 08:13');
		expect(recentTime(new Date(2026, 11, 23, 23, 40).toISOString(), now)).toBe('yesterday, 23:40');
		expect(recentTime(new Date(2026, 11, 20, 7, 5).toISOString(), now)).toBe('20 Dec 2026, 07:05');
	});

	it('speaks Polish', () => {
		document.documentElement.lang = 'pl';
		expect(recentTime(new Date(2026, 11, 23, 23, 40).toISOString(), now)).toBe('wczoraj, 23:40');
	});

	it('keeps text that is not a time', () => {
		expect(recentTime('soon', now)).toBe('soon');
	});
});

describe('zoneName', () => {
	it('uses words, and keeps a zone it does not know', () => {
		document.documentElement.lang = 'pl';
		expect(zoneName('Europe/Warsaw')).toBe('czas środkowoeuropejski');
		expect(zoneName('Nowhere/City')).toBe('Nowhere/City');
	});
});

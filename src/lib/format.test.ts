import { beforeEach, describe, expect, it } from 'vitest';
import {
	formatBytes,
	formatDate,
	formatDateTime,
	formatDelta,
	formatMinutes,
	formatRange,
	relativeDay
} from './format';

const plain = (text: string) => text.replace(/[  ]/g, ' ');

beforeEach(() => {
	document.documentElement.lang = 'pl';
});

describe('formatDate', () => {
	it('marks a missing date and keeps text that is not a date', () => {
		expect(formatDate(null)).toBe('—');
		expect(formatDate(' ')).toBe('—');
		expect(formatDate('kiedyś')).toBe('kiedyś');
	});

	it('prints calendar dates in the chosen language without a time zone shift', () => {
		expect(plain(formatDate('2026-12-24'))).toBe('24 gru 2026');
		expect(plain(formatDate('2026-12-24', 'day'))).toBe('24 gru');
		expect(plain(formatDate('2026-12', 'month'))).toBe('grudzień 2026');
		document.documentElement.lang = 'en';
		expect(formatDate('2026-12-24')).toBe('24 Dec 2026');
	});
});

describe('formatRange', () => {
	it('names the year once unless the period crosses it', () => {
		expect(plain(formatRange('2026-12-18', '2026-12-24'))).toBe('18 gru – 24 gru 2026');
		expect(plain(formatRange('2025-12-30', '2026-01-02'))).toBe('30 gru 2025 – 2 sty 2026');
		expect(plain(formatRange('2026-12-24', '2026-12-24'))).toBe('24 gru 2026');
	});
});

describe('formatDateTime', () => {
	it('uses the time zone of the record and survives an unknown one', () => {
		expect(plain(formatDateTime('2026-12-24T06:30:00Z', 'Europe/Warsaw'))).toContain('07:30');
		expect(formatDateTime('2026-12-24T06:30:00Z', 'Mars/Base')).toContain('2026');
	});
});

describe('relativeDay', () => {
	it('names nearby days and widens the unit with distance', () => {
		expect(relativeDay('2026-12-24', '2026-12-24')).toBe('dzisiaj');
		expect(relativeDay('2026-12-23', '2026-12-24')).toBe('wczoraj');
		expect(relativeDay('2026-12-21', '2026-12-24')).toBe('3 dni temu');
		expect(relativeDay('2026-08-24', '2026-12-24')).toBe('4 miesiące temu');
		expect(relativeDay('2021-12-24', '2026-12-24')).toBe('5 lat temu');
	});
});

describe('figures', () => {
	it('signs a change with a true minus', () => {
		expect(formatDelta(-1.25)).toBe('−1,25');
		expect(formatDelta(3)).toBe('+3');
		expect(formatDelta(0)).toBe('0');
	});

	it('turns minutes into hours', () => {
		expect(formatMinutes(452)).toBe('7 h 32 min');
		expect(formatMinutes(120)).toBe('2 h');
		expect(formatMinutes(45)).toBe('45 min');
	});

	it('formats bytes with binary units', () => {
		expect(formatBytes(0)).toBe('0 B');
		expect(formatBytes(512)).toBe('512 B');
		expect(formatBytes(2048)).toBe('2,0 KB');
	});
});

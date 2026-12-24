import { describe, expect, it } from 'vitest';
import { parsePage, confirmedResults, emptyCandidate } from './report';

describe('Polish laboratory reports', () => {
	it('retains ambiguous H or L suffixes in analyte names for review', () => {
		const { rows } = parsePage('Witamina H 50 ng/l 20 - 100\nTest L 7 mg/l 0-8', 1, false);
		expect(rows.map((r) => [r.key, r.uncertain])).toEqual([
			['witamina_h', true],
			['test_l', true]
		]);
	});
	it('says why a row needs a closer look', () => {
		const text = 'CRP 1 mg/l 0-5\nTest L 7 mg/l 0-8\nTSH 3 mIU/l wg wieku';
		const doubts = (ocr: boolean) => parsePage(text, 1, ocr).rows.map((r) => r.doubt);
		expect(doubts(false)).toEqual([null, 'name', 'range']);
		expect(doubts(true)).toEqual(['scan', 'scan', 'scan']);
	});
	it('extracts Polish labels, qualifiers, dates, range and page as unchecked suggestions', () => {
		const { date, rows } = parsePage(
			'Data urodzenia: 2001-02-03\nData pobrania: 09.11.2026 10:30\nPłytki krwi   ≤ 100,25    tys/µl   120 – 350\nCRP  <0,1 mg/l 0-5',
			3,
			false
		);
		expect(date).toBe('2026-11-09');
		expect(rows).toHaveLength(2);
		expect(rows[0]).toMatchObject({
			name: 'Płytki krwi',
			key: 'plytki_krwi',
			unit: 'tys/µl',
			page: 3,
			confirmed: false,
			uncertain: false
		});
		expect(confirmedResults(rows)).toEqual([]);
		rows[0].confirmed = true;
		rows[0].value = '≤ 102,25';
		expect(confirmedResults(rows)).toEqual([
			expect.objectContaining({
				page: 3,
				value: '≤ 102,25',
				reference: '120 – 350'
			})
		]);
	});
	it('leaves scans, conflicting dates and unknown ranges for verification', () => {
		expect(parsePage('', 1, false).rows).toEqual([]);
		const { date, rows } = parsePage(
			'Pobrano: 2026-03-10\nData wykonania: 11/03/2026\nTSH 3,21 mIU/l wg wieku\nSód 139 mmol/l 135 - 145',
			2,
			true
		);
		expect(date).toBe('');
		expect(rows).toHaveLength(2);
		expect(rows.every((r) => r.uncertain && !r.confirmed)).toBe(true);
		expect(rows[0].reference).toBe('');
		expect(rows[0].original).toContain('wg wieku');
	});
	it('limits malformed, oversized and excessive input', () => {
		expect(
			parsePage('Data badania: 31.02.2026\n' + 'A'.repeat(513) + ' 123 mg/dl\n%PDF-1.6', 1, false)
		).toEqual({ rows: [], date: '' });
		expect(parsePage('Test 1 mg/dl\n'.repeat(200), 1, false).rows).toHaveLength(100);
	});
	it('checks manual values without converting blanks and duplicates into results', () => {
		const row = { ...emptyCandidate(4), confirmed: true, name: 'TSH', key: 'tsh', value: '> 1,27' };
		expect(confirmedResults([row])[0]).toMatchObject({
			value: '> 1,27',
			reference: '',
			page: 4
		});
		for (const value of ['', '1,2.3', '1O', '0x20', 'Infinity'])
			expect(() => confirmedResults([{ ...row, value }])).toThrow();
		expect(() => confirmedResults([{ ...row, reference: '10-1' }])).toThrow();
		expect(() => confirmedResults([row, { ...row, page: 5 }])).toThrow(/Duplicate/);
	});
});

import { describe, expect, it } from 'vitest';
import { dayNumber, formatScore, groupMean, phase, verdict, type Experiment } from './experiments';

const plan = { start_on: '2026-03-23' } as Experiment['plan'];

describe('experiments', () => {
	it('counts plan days across a clock change and stays inside the plan', () => {
		expect(dayNumber({ plan, today: '2026-03-23' })).toBe(1);
		expect(dayNumber({ plan, today: '2026-03-30' })).toBe(8);
		expect(dayNumber({ plan, today: '2026-05-01' })).toBe(28);
	});

	it('averages every rated day of one kind, not the weekly averages', () => {
		const weeks = [
			{ count: 6, mean: 5 },
			{ count: 7, mean: 7 },
			{ count: 0, mean: null },
			{ count: 2, mean: 9 }
		];
		expect(groupMean({ weeks }, 'ABBA', 'A')).toBe(6);
		expect(groupMean({ weeks }, 'ABBA', 'B')).toBe(7);
		expect(
			groupMean({ weeks: weeks.map(() => ({ count: 0, mean: null })) }, 'ABBA', 'A')
		).toBeNull();
	});

	it('knows whether an experiment runs, waits for a decision or is closed', () => {
		const running = { decision: '', stopped_on: '', complete: false } as Experiment;
		expect(phase(running)).toBe('running');
		expect(phase({ ...running, complete: true })).toBe('deciding');
		expect(phase({ ...running, stopped_on: '2026-03-30' })).toBe('deciding');
		expect(phase({ ...running, stopped_on: '2026-03-30', decision: 'drop' })).toBe('decided');
	});

	it('puts the server’s conclusion and reasons into plain words', () => {
		const met = { conclusion: 'B met the improvement threshold.', reason: '' };
		const sparse = { conclusion: '', reason: 'Week 3 has fewer than 5 entries.' };
		expect(verdict(met)).toBe('The new habit met the improvement threshold.');
		expect(verdict(sparse)).toBe('Too few entries in week 3. It needs at least 5.');
		document.documentElement.lang = 'pl';
		expect(verdict(met)).toBe('Nowy nawyk osiągnął próg poprawy.');
		expect(verdict(sparse)).toBe('Za mało wpisów w tygodniu 3. Potrzeba co najmniej 5.');
		expect(verdict({ conclusion: '', reason: 'Stopped early.' })).toBe('Zakończono przed czasem.');
		expect(formatScore(7)).toBe('7,00');
		expect(formatScore(null)).toBe('—');
	});
});

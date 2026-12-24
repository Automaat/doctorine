import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import type { Experiment } from '$lib/experiments';
import CheckIn from './CheckIn.svelte';

afterEach(cleanup);

function morning(): Experiment {
	const comparison = { weeks: [], difference: null, reason: 'Missing entries', conclusion: '' };
	return {
		id: 1,
		version: 2,
		plan: {
			habit: 'reading',
			outcome: 'energy',
			threshold: 1,
			start_on: '2026-03-23',
			order: 'ABBA',
			time_zone: 'Europe/Warsaw',
			previous_day: true
		},
		today: '2026-03-30',
		last_due: '2026-03-29',
		end_on: '2026-04-19',
		complete: false,
		stopped_on: '',
		decision: '',
		entries: { '2026-03-28': { score: 3, adhered: false, secondary: 6, confounder: 'Travel' } },
		all: comparison,
		unflagged: comparison
	};
}

it('records Monday morning energy against Sunday’s routine without fetching wearable data', async () => {
	const save = vi.fn();
	const fetchData = vi.spyOn(globalThis, 'fetch');
	try {
		render(CheckIn, { props: { experiment: morning(), saving: false, save } });
		expect(screen.getByText('For: yesterday, Sun 29 Mar · usual day')).toBeTruthy();
		expect(screen.queryByRole('option', { name: /30 Mar/ })).toBeNull();
		await fireEvent.click(screen.getByRole('radio', { name: '7' }));
		await fireEvent.click(screen.getByLabelText('Yes'));
		await fireEvent.click(screen.getByText('Save check-in'));
		expect(save).toHaveBeenCalledWith({
			date: '2026-03-29',
			entry: { score: 7, adhered: true, secondary: null, confounder: '' }
		});
		expect(fetchData).not.toHaveBeenCalled();
	} finally {
		fetchData.mockRestore();
	}
});

it('loads the selected correction without copying its values to a missing day', async () => {
	render(CheckIn, { props: { experiment: morning(), saving: false, save: vi.fn() } });
	const select = screen.getByLabelText('Day of the entry');
	await fireEvent.change(select, { target: { value: '2026-03-28' } });
	expect(screen.getByRole('radio', { name: '3', checked: true })).toBeTruthy();
	expect(screen.getByDisplayValue('Travel')).toBeTruthy();
	expect((screen.getByLabelText('Mood, from 1 to 10') as HTMLSelectElement).value).toBe('6');
	await fireEvent.change(select, { target: { value: '2026-03-29' } });
	expect(screen.queryByRole('radio', { checked: true })).toBeNull();
	expect(screen.queryByDisplayValue('Travel')).toBeNull();
});

it('sends the optional details and shows why a save failed beside the button', async () => {
	const save = vi.fn().mockRejectedValue(new Error('This experiment changed.'));
	render(CheckIn, { props: { experiment: morning(), saving: false, save } });
	await fireEvent.click(screen.getByRole('radio', { name: '4' }));
	await fireEvent.click(screen.getByLabelText('No'));
	await fireEvent.input(screen.getByLabelText('Anything unusual that day?'), {
		target: { value: ' Travel ' }
	});
	await fireEvent.change(screen.getByLabelText('Mood, from 1 to 10'), { target: { value: '5' } });
	await fireEvent.click(screen.getByText('Save check-in'));
	expect(save).toHaveBeenCalledWith({
		date: '2026-03-29',
		entry: { score: 4, adhered: false, secondary: 5, confounder: 'Travel' }
	});
	await screen.findByText('This experiment changed.');
	expect(screen.getByRole('radio', { name: '4', checked: true })).toBeTruthy();
});

it('waits for the first morning when nothing is due yet', () => {
	document.documentElement.lang = 'pl';
	const first = { ...morning(), today: '2026-03-23', last_due: '2026-03-22', entries: {} };
	render(CheckIn, { props: { experiment: first, saving: false, save: vi.fn() } });
	expect(screen.getByRole('heading', { name: 'Pierwszy wpis jutro rano' })).toBeTruthy();
	expect(screen.queryByRole('radio')).toBeNull();
});

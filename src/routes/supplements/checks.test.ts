import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { Day } from '$lib/supplements';
import Checks from './Checks.svelte';
import Preview from './Preview.svelte';
import { byIngredient, exceeds, timing } from './checks';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));
afterEach(cleanup);

function preview(): Day {
	return {
		date: '2026-03-29',
		totals: [],
		products: [
			{
				name: 'Blend',
				supplement_id: 1,
				revision: 1,
				phase: 'A',
				dose: { servings: '2', times: ['06:00', '11:59'] },
				product: { amount: '', unit: '' },
				product_cycle_average: '',
				components: [
					{ name: 'Calcium', amount: '400', unit: 'mg', elemental: true, cycle_average: '200' },
					{ name: 'Zinc', amount: '80', unit: 'mg', elemental: true, cycle_average: '40' },
					{ name: 'Magnesium', amount: '0.8', unit: 'g', elemental: true, cycle_average: '0.4' }
				]
			},
			{
				name: 'Blend',
				supplement_id: 2,
				revision: 2,
				phase: 'Daily',
				dose: { servings: '1', times: null },
				product: { amount: '', unit: '' },
				product_cycle_average: '',
				components: [
					{ name: 'ZINC', amount: '500', unit: 'IU', elemental: false, cycle_average: '500' }
				]
			}
		],
		elemental_mg: {
			zinc: { day: '80', average: '40', incomplete: true },
			magnesium: { day: '800', average: '400', incomplete: false }
		},
		levothyroxine: [
			{ name: 'Synthroid', date: '2026-03-29', offset: 0, time: '08:00', uncertain: false }
		]
	};
}

const warning = (title: string) =>
	screen.getByText(title, { selector: '.sui-callout-title' }).closest<HTMLElement>('.sui-callout')!;

it('keeps duplicates visible with unknown coverage and shows sources and distinct daily and habitual comparisons', async () => {
	render(Checks, { props: { day: preview() } });
	const duplicate = within(warning('Possible duplicate · Zinc'));
	expect(duplicate.getAllByText('Blend')).toHaveLength(2);
	expect(duplicate.getByText(/500 IU.*time unknown/)).toBeTruthy();
	expect(duplicate.getByRole('link', { name: /NIH ODS, supplement safety/ })).toBeTruthy();
	const conflict = within(warning('Possible timing conflict · Synthroid'));
	expect(conflict.getByText(/29 Mar 2026, 08:00/)).toBeTruthy();
	expect(conflict.getByRole('link', { name: /DailyMed, Synthroid/ }).getAttribute('rel')).toContain(
		'noreferrer'
	);
	expect(screen.getByText(/No warning does not mean a combination is safe/)).toBeTruthy();
	const population = screen.getByRole('combobox');
	expect(screen.queryByText(/up to 40 mg\/day/)).toBeNull();
	await fireEvent.change(population, { target: { value: 'other' } });
	expect(screen.queryByText(/up to 40 mg\/day/)).toBeNull();
	await fireEvent.change(population, { target: { value: 'adult' } });
	expect(screen.getByText(/Average a day · 40 mg, comparison undetermined/)).toBeTruthy();
	expect(screen.getByText(/This day · 80 mg, above the daily reference/)).toBeTruthy();
	expect(screen.getByText(/Average a day · 400 mg, above the habitual limit/)).toBeTruthy();
	expect(screen.getByText(/Food intake is unknown/)).toBeTruthy();
	expect(screen.getByText(/Supplements and medicines only/)).toBeTruthy();
	expect(screen.getByText(/Partial calculation/)).toBeTruthy();
	for (const mineral of ['Magnesium', 'Zinc']) {
		expect(
			screen.getByRole('link', { name: new RegExp(mineral + ', Table 3') }).getAttribute('href')
		).toContain('ods.od.nih.gov');
	}
});

it('compares exact decimal thresholds without rounding or inferring missing values', () => {
	expect(exceeds('39.999999999999999999', 40)).toBe(false);
	expect(exceeds('40.000', 40)).toBe(false);
	expect(exceeds('350.000000000000000001', 350)).toBe(true);
	expect(exceeds('', 350)).toBe(false);
});

it.each([true, false])(
	'keeps comparisons uncertain when food or medicine intake is missing (incomplete=%s)',
	async (incomplete) => {
		const day = preview();
		const magnesium = incomplete ? '349' : '350';
		day.elemental_mg.zinc = { day: '39', average: '39', incomplete };
		day.elemental_mg.magnesium = { day: magnesium, average: magnesium, incomplete: false };
		day.products[0].phase = 'Daily';
		day.products[0].components = [
			{ name: 'Zinc', amount: '39', cycle_average: '39', unit: 'mg', elemental: true },
			{
				name: 'Magnesium',
				amount: magnesium,
				cycle_average: magnesium,
				unit: 'mg',
				elemental: true
			}
		];
		if (incomplete) {
			Object.assign(day.products[1].components[0], {
				amount: '',
				cycle_average: '',
				unit: 'mg',
				elemental: true
			});
		} else {
			day.products.pop();
		}
		render(Checks, { props: { day } });
		await fireEvent.change(screen.getByRole('combobox'), { target: { value: 'adult' } });
		expect(screen.getByText(/Average a day · 39 mg, comparison undetermined/)).toBeTruthy();
		expect(screen.getByText(/This day · 39 mg, comparison undetermined/)).toBeTruthy();
		expect(
			screen.getByText(`Average a day · ${magnesium} mg, comparison undetermined`)
		).toBeTruthy();
		expect(screen.getByText(`This day · ${magnesium} mg, comparison undetermined`)).toBeTruthy();
	}
);

it('excludes off days and checks either side of midnight against adjacent treatment dates', () => {
	const day = preview();
	const groups = byIngredient(day);
	const dose = day.products[0].dose;
	const tablet = day.levothyroxine[0];
	dose.times = ['04:00', '12:00'];
	expect(timing(day, groups)).toEqual([]);
	dose.times = ['12:00', '11:59'];
	expect(timing(day, groups)[0].conflict).toBe(true);
	dose.times = ['04:01'];
	expect(timing(day, groups)[0].conflict).toBe(true);
	dose.times = ['23:00'];
	tablet.time = '02:59';
	expect(timing(day, groups)).toEqual([]);
	tablet.offset = 1;
	expect(timing(day, groups)[0].conflict).toBe(true);
	tablet.time = '03:00';
	expect(timing(day, groups)).toEqual([]);
	tablet.offset = -1;
	tablet.time = '23:01';
	dose.times = ['03:00'];
	expect(timing(day, groups)[0].conflict).toBe(true);
	dose.servings = '0.0';
	dose.times = [];
	render(Checks, { props: { day } });
	expect(screen.queryByText(/Possible duplicate|Timing unresolved|Possible timing/)).toBeNull();
});

it('shows missing information without asserting a conflict', () => {
	const day = preview();
	day.products[0].components[0].name = 'Iron';
	day.products[0].dose.times = [];
	day.levothyroxine[0].name = 'Levothyroxine';
	day.levothyroxine[0].time = '';
	day.levothyroxine.push({ ...day.levothyroxine[0], offset: 1, date: '2026-03-30' });
	render(Checks, { props: { day } });
	expect(screen.getByText(/Timing unresolved/)).toBeTruthy();
	expect(screen.getByText(/medication time unknown/)).toBeTruthy();
	expect(screen.getByText(/DailyMed, Levothyroxine sodium tablets/)).toBeTruthy();
	expect(screen.queryByText(/Possible timing conflict/)).toBeNull();
});

it('refreshes checks when a selected day has no active doses or applicable medication', async () => {
	const day = preview();
	const off = preview();
	off.date = '2026-03-30';
	off.levothyroxine = [];
	off.products[0].dose = { servings: '0', times: [] };
	for (const c of off.products[0].components) c.amount = '0';
	off.elemental_mg.zinc.day = '0';
	off.elemental_mg.magnesium.day = '0';
	vi.mocked(api.get).mockResolvedValue([day, off]);
	render(Preview);
	expect(await screen.findByText(/Possible duplicate/)).toBeTruthy();
	await fireEvent.change(screen.getByRole('combobox'), { target: { value: 'adult' } });
	await fireEvent.click(screen.getByText('Tomorrow'));
	expect(screen.getByText(/No matching levothyroxine/)).toBeTruthy();
	expect(screen.queryByText(/Possible timing conflict|Possible duplicate/)).toBeNull();
	expect(screen.getByText(/Average a day · 400 mg, above the habitual limit/)).toBeTruthy();
	expect(screen.getAllByText(/This day · 0 mg, comparison undetermined/)).toHaveLength(2);
});

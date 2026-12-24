import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { Day, Mineral } from '$lib/supplements';
import Checks from './Checks.svelte';
import Preview from './Preview.svelte';
import { byIngredient, duplicates, exceeds, timing } from './checks';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));
afterEach(() => {
	cleanup();
	document.documentElement.lang = 'en';
});

function component(name: string, minerals: Mineral[], amount = '') {
	return {
		name,
		minerals,
		amount,
		unit: 'mg' as const,
		elemental: true,
		cycle_average: amount
	};
}

function product(
	supplement_id: number,
	name: string,
	components: Day['products'][number]['components'],
	minerals: Mineral[] = []
): Day['products'][number] {
	return {
		supplement_id,
		name,
		components,
		minerals,
		revision: 1,
		phase: 'Daily',
		dose: { servings: '1', times: ['08:00'] },
		product: { amount: '', unit: '' },
		product_cycle_average: ''
	};
}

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
					{ ...component('Calcium', ['calcium'], '400'), cycle_average: '200' },
					{ ...component('Zinc', ['zinc'], '80'), cycle_average: '40' },
					{ ...component('Magnesium', ['magnesium'], '0.8'), unit: 'g', cycle_average: '0.4' }
				],
				minerals: []
			},
			{
				name: 'Blend',
				supplement_id: 2,
				revision: 2,
				phase: 'Daily',
				dose: { servings: '1', times: null },
				product: { amount: '', unit: '' },
				product_cycle_average: '',
				components: [{ ...component('ZINC', ['zinc'], '500'), unit: 'IU', elemental: false }],
				minerals: []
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
			component('Zinc', ['zinc'], '39'),
			component('Magnesium', ['magnesium'], magnesium)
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

it('treats one mineral under different names as the same ingredient', () => {
	const day = preview();
	day.products = [
		product(1, 'Magnez Forte', [component('Cytrynian magnezu', ['magnesium'], '200')]),
		product(2, 'Sen', [component('Magnesium', ['magnesium'], '100'), component('Melatonina', [])]),
		product(3, 'Magnez', [], ['magnesium']),
		product(4, 'Noc', [component('melatonina', [])]),
		product(5, 'Kości', [
			component('Węglan wapnia', ['calcium'], '500'),
			component('Cytrynian wapnia', ['calcium'], '100')
		])
	];
	const found = duplicates(byIngredient(day)).map(({ key, entries }) => [
		key,
		entries.map((entry) => entry.product.supplement_id)
	]);
	expect(found).toEqual([
		['magnesium', [1, 2, 3]],
		['melatonina', [2, 4]]
	]);
});

it('warns once about one ingredient that holds both calcium and iron', () => {
	const day = preview();
	day.products = [product(1, 'Mieszanka', [component('Wapń i żelazo', ['calcium', 'iron'])])];
	expect(timing(day, byIngredient(day))).toHaveLength(1);
});

it('warns in Polish about supplements known only by their names', async () => {
	document.documentElement.lang = 'pl';
	const day = preview();
	day.products = [
		product(1, 'Żelazo', [], ['iron']),
		product(2, 'Magnez', [], ['magnesium']),
		product(3, 'Magnez na noc', [component('Cytrynian magnezu', ['magnesium'], '400')])
	];
	day.elemental_mg = { magnesium: { day: '400', average: '400', incomplete: true } };
	day.levothyroxine[0].name = 'Euthyrox N 50';
	render(Checks, { props: { day } });
	const words = (title: string) => warning(title).textContent.replace(/\s+/g, ' ');
	expect(words('Możliwy konflikt godzin · Euthyrox N 50')).toContain(
		'Żelazo, ilość nieznana (1 porcja o 08:00)'
	);
	const repeat = words('Możliwe powtórzenie · Magnez');
	expect(repeat).toContain('Magnez, ilość nieznana (1 porcja o 08:00)');
	expect(repeat).toContain('Magnez na noc, Cytrynian magnezu (czysty pierwiastek) 400 mg');
	await fireEvent.change(screen.getByRole('combobox'), { target: { value: 'adult' } });
	expect(
		screen.getByText(/Średnio na dzień · 400 mg, powyżej normy dla stałego spożycia/)
	).toBeTruthy();
});

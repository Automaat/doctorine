import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { habits } from '$lib/experiments';
import Page from './+page.svelte';

vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/experiments') } }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
});

it('offers only returned routines and submits the choice that matches the displayed reason', async () => {
	const fetch = vi
		.fn()
		.mockResolvedValueOnce(
			Response.json({
				available: [
					{ habit: 'wind_down', reason: 'Changes only timing.' },
					{ habit: 'ventilation', reason: 'No monitor needed.' }
				],
				excluded: ['Walking is hidden because you chose seated movement.']
			})
		)
		.mockResolvedValueOnce(
			Response.json({ detail: 'Preferences changed. Reload.' }, { status: 422 })
		);
	vi.stubGlobal('fetch', fetch);
	render(Page, { props: { data: { user: null, experiments: [] } } });
	await screen.findByText('Changes only timing.');
	await fireEvent.click(screen.getByText('Why some routines are hidden'));
	screen.getByText('Walking is hidden because you chose seated movement.');
	expect(fetch).toHaveBeenCalledWith(
		'/api/experiments/presets',
		expect.objectContaining({ method: 'GET' })
	);
	const select = screen.getByRole('combobox', { name: 'Routine B' });
	expect(Array.from(select.querySelectorAll('option'), (o) => o.textContent)).toEqual([
		habits.wind_down,
		habits.ventilation
	]);
	await fireEvent.change(select, { target: { value: 'ventilation' } });
	screen.getByText('No monitor needed.');
	await fireEvent.click(screen.getByRole('button', { name: 'Start experiment' }));
	await screen.findByText('Preferences changed. Reload.');
	expect(fetch).toHaveBeenLastCalledWith(
		'/api/experiments',
		expect.objectContaining({
			method: 'POST',
			body: expect.stringContaining('"habit":"ventilation"')
		})
	);
});

it('does not fall back to unfiltered routines if preferences cannot be loaded', async () => {
	vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({}, { status: 500 })));
	render(Page, { props: { data: { user: null, experiments: [] } } });
	await screen.findByText(/Cannot load routines/);
	expect(screen.getByRole('combobox', { name: 'Routine B' }).querySelector('option')).toBeNull();
	expect(screen.getByRole('button', { name: 'Start experiment' }).hasAttribute('disabled')).toBe(
		true
	);
});

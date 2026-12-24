import { fireEvent, screen, within } from '@testing-library/svelte';

const group = (name: string) => screen.getByRole('radiogroup', { name });

/** Taps one of the five steps of a rating. */
export async function rate(name: string, step: number) {
	await fireEvent.click(within(group(name)).getByRole('radio', { name: new RegExp(`^${step}`) }));
}

/** The chosen step of a rating, or nothing. */
export function rated(name: string) {
	const chosen = within(group(name))
		.getAllByRole<HTMLInputElement>('radio')
		.find((radio) => radio.checked);
	return chosen && Number(chosen.value);
}

/** The acts a menu offers. jsdom never shows a popover, so they are read as text. */
export async function acts(menu: string | RegExp) {
	const trigger = await screen.findByRole('button', { name: menu });
	const list = document.getElementById(trigger.getAttribute('aria-controls') ?? '');
	const items = [...(list?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];
	return { trigger, items: items.map((item) => ({ item, name: item.textContent?.trim() ?? '' })) };
}

/** Opens a menu by its trigger and chooses one of its acts. */
export async function choose(menu: string | RegExp, act: string) {
	const { trigger, items } = await acts(menu);
	const chosen = items.find(({ name }) => name.startsWith(act));
	if (!chosen) throw new Error(`No "${act}" among ${items.map(({ name }) => name).join(', ')}`);
	await fireEvent.click(trigger);
	await fireEvent.click(chosen.item);
}

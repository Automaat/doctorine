import { expect, test } from '@playwright/test';

test('every area opens from the sidebar', async ({ page }) => {
	await page.goto('/');
	const heading = page.getByRole('main').getByRole('heading', { level: 1 });
	await expect(heading).toHaveText('Today');
	const sidebar = page.getByRole('navigation', { name: 'Doctorine pages' });
	for (const [link, title] of [
		['Week', 'Weekly review'],
		['Journal', 'Journal'],
		['Results', 'Lab results'],
		['Measurements', 'Measurements'],
		['Medicines', 'Supplements'],
		['Conditions', 'Conditions'],
		['Doctor visit', 'Doctor visit'],
		['Habits', 'Habit experiments'],
		['Settings', 'Settings'],
		['Today', 'Today']
	]) {
		await sidebar.getByRole('link', { name: link, exact: true }).click();
		await expect(heading).toHaveText(title);
	}
});

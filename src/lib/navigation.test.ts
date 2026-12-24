import { describe, expect, it } from 'vitest';
import { areaAt, areas, sections, tabAt } from './navigation';

describe('places', () => {
	it.each([
		['/', '/', undefined],
		['/examinations', '/results', '/examinations'],
		['/examinations/12', '/results', '/examinations'],
		['/results/tsh', '/results', '/results'],
		['/weights', '/measurements', '/weights'],
		['/treatments', '/supplements', '/treatments'],
		['/journal/timeline', '/journal', '/journal/timeline'],
		['/settings/calendar', '/settings', '/settings/connections'],
		['/settings/connections/garmin', '/settings', '/settings/connections']
	])('%s stands in %s', (path, area, tab) => {
		const found = areaAt(path);
		expect(found?.href).toBe(area);
		expect(found && tabAt(found, path)).toBe(tab);
	});

	it('claims no place for an unknown address', () => {
		expect(areaAt('/nowhere')).toBeUndefined();
		expect(areaAt('/weightsandmore')).toBeUndefined();
	});

	it('reaches every area from the sidebar', () => {
		const listed = sections().flatMap(({ items }) => items.map(({ href }) => href));
		expect(listed.toSorted()).toEqual(
			Object.values(areas())
				.map(({ href }) => href)
				.toSorted()
		);
	});
});

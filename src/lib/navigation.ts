import type { IconName, NavSection, TabItem } from '@smykla-skalski/sui';
import { tr } from './i18n';

export type Area = {
	href: string;
	label: string;
	icon: IconName;
	/** The pages this area holds, as tabs. The area opens on the first one. */
	tabs?: TabItem[];
};

type AreaKey =
	| 'today'
	| 'week'
	| 'journal'
	| 'results'
	| 'measurements'
	| 'medicines'
	| 'illnesses'
	| 'visit'
	| 'habits'
	| 'settings';

/** Every place in the app, in the reader's language. Read it while rendering. */
export function areas(): Record<AreaKey, Area> {
	return {
		today: { href: '/', label: tr('Dziś', 'Today'), icon: 'sun' },
		week: { href: '/weekly', label: tr('Tydzień', 'Week'), icon: 'calendar' },
		journal: {
			href: '/journal',
			label: tr('Dziennik', 'Journal'),
			icon: 'editor',
			tabs: [
				{ href: '/journal', label: tr('Wpisy', 'Entries') },
				{ href: '/journal/timeline', label: tr('Podróże i dni', 'Travel and days') },
				{ href: '/journal/comparisons', label: tr('Porównania', 'Comparisons') },
				{ href: '/journal/assistant', label: tr('Asystent', 'Assistant') }
			]
		},
		results: {
			href: '/results',
			label: tr('Wyniki', 'Results'),
			icon: 'file-valid',
			tabs: [
				{ href: '/results', label: tr('Wskaźniki', 'Markers') },
				{ href: '/examinations', label: tr('Badania', 'Exams') },
				{ href: '/documents', label: tr('Dokumenty', 'Documents') },
				{ href: '/history', label: tr('Zapytaj', 'Ask') }
			]
		},
		measurements: {
			href: '/measurements',
			label: tr('Pomiary', 'Measurements'),
			icon: 'gauge',
			tabs: [
				{ href: '/measurements', label: tr('Wszystkie', 'All') },
				{ href: '/weights', label: tr('Masa ciała', 'Weight') },
				{ href: '/blood-pressure', label: tr('Ciśnienie', 'Blood pressure') }
			]
		},
		medicines: {
			href: '/supplements',
			label: tr('Leki i suplementy', 'Medicines'),
			icon: 'tag',
			tabs: [
				{ href: '/supplements', label: tr('Suplementy', 'Supplements') },
				{ href: '/treatments', label: tr('Historia leczenia', 'Treatment history') }
			]
		},
		illnesses: { href: '/illnesses', label: tr('Choroby', 'Conditions'), icon: 'shield' },
		visit: { href: '/visit', label: tr('Wizyta u lekarza', 'Doctor visit'), icon: 'user' },
		habits: { href: '/experiments', label: tr('Nawyki', 'Habits'), icon: 'check' },
		settings: {
			href: '/settings',
			label: tr('Ustawienia', 'Settings'),
			icon: 'gear',
			tabs: [
				{ href: '/settings', label: tr('Ogólne', 'General') },
				{ href: '/settings/privacy', label: tr('Zgody', 'Consents') },
				{ href: '/settings/connections', label: tr('Połączenia', 'Connections') },
				{ href: '/settings/account', label: tr('Konto i dostęp', 'Account and access') }
			]
		}
	};
}

export function sections(): NavSection[] {
	const all = areas();
	return [
		{ items: [all.today, all.week, all.journal] },
		{
			label: tr('Zdrowie', 'Health'),
			items: [all.results, all.measurements, all.medicines, all.illnesses]
		},
		{ label: tr('Plany', 'Plans'), items: [all.visit, all.habits] },
		{ items: [all.settings] }
	].map((section) => ({
		...section,
		items: section.items.map(({ href, label, icon }) => ({ href, label, icon }))
	}));
}

const holds = (href: string, path: string) =>
	href === '/' ? path === '/' : path === href || path.startsWith(`${href}/`);

/** The area a path belongs to, found through its tabs as well as its own address. */
export function areaAt(path: string): Area | undefined {
	return Object.values(areas()).find((area) =>
		[area, ...(area.tabs ?? [])].some(({ href }) => holds(href, path))
	);
}

/** Pages whose address predates the tab they now belong to. */
const adopted: Record<string, string> = { '/settings/calendar': '/settings/connections' };

/** The most specific tab a path stands on, so a detail page keeps its list's tab. */
export function tabAt(area: Area, path: string): string | undefined {
	if (adopted[path]) return adopted[path];
	return area.tabs
		?.map(({ href }) => href)
		.filter((href) => holds(href, path))
		.sort((left, right) => right.length - left.length)[0];
}

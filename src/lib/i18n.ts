import { browser } from '$app/environment';
import { page } from '$app/state';

export type Locale = 'pl' | 'en';

export const defaultLocale: Locale = 'pl';
export const localeCookie = 'doctorine_lang';

const oneYear = 365 * 24 * 60 * 60;

export function parseLocale(value: unknown): Locale {
	return value === 'en' ? 'en' : defaultLocale;
}

/**
 * Reads the request's language from the layout data. The document's own language stands in for
 * error pages and components mounted outside the layout. On the server, call it only while
 * rendering, because `page` belongs to the request being rendered.
 */
export function locale(): Locale {
	const chosen = page.data?.locale;
	if (chosen) return parseLocale(chosen);
	return parseLocale(browser ? document.documentElement.lang : undefined);
}

/** Picks the words for the current language. Both languages sit at the call site. */
export function tr(pl: string, en: string): string {
	return locale() === 'en' ? en : pl;
}

/** The tag for `Intl` formatters, with day-first dates in both languages. */
export function localeTag(): string {
	return tr('pl-PL', 'en-GB');
}

/** Chooses the noun form for a count: Polish takes one, few and many, English one and other. */
export function plural(n: number, pl: [string, string, string], en: [string, string]): string {
	if (locale() === 'en') return n === 1 ? en[0] : en[1];
	const form = new Intl.PluralRules('pl-PL').select(n);
	if (form === 'one') return pl[0];
	return form === 'many' ? pl[2] : pl[1];
}

/** Joins a count to its noun, such as "5 wyników" or "5 results". */
export function count(n: number, pl: [string, string, string], en: [string, string]): string {
	return `${new Intl.NumberFormat(localeTag()).format(n)} ${plural(n, pl, en)}`;
}

/** Stores the choice on this device and reloads, so the server renders in the new language. */
export function chooseLocale(next: Locale) {
	const secure = location.protocol === 'https:' ? '; Secure' : '';
	document.cookie = `${localeCookie}=${next}; Path=/; Max-Age=${oneYear}; SameSite=Lax${secure}`;
	location.reload();
}

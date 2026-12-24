import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { chooseLocale, count, locale, parseLocale, tr } from './i18n';

const results: [[string, string, string], [string, string]] = [
	['wynik', 'wyniki', 'wyników'],
	['result', 'results']
];

describe('language choice', () => {
	it('is Polish unless English was chosen', () => {
		expect(parseLocale(undefined)).toBe('pl');
		expect(parseLocale('de')).toBe('pl');
		expect(parseLocale('en')).toBe('en');
		document.documentElement.lang = '';
		expect(locale()).toBe('pl');
		expect(tr('Dziś', 'Today')).toBe('Dziś');
	});

	it('follows the document outside the layout', () => {
		document.documentElement.lang = 'en';
		expect(tr('Dziś', 'Today')).toBe('Today');
	});
});

describe('count', () => {
	beforeEach(() => {
		document.documentElement.lang = 'pl';
	});

	it.each([
		[0, '0 wyników'],
		[1, '1 wynik'],
		[2, '2 wyniki'],
		[5, '5 wyników'],
		[12, '12 wyników'],
		[22, '22 wyniki'],
		[1.5, '1,5 wyniki']
	])('picks the Polish form for %s', (n, text) => {
		expect(count(n, ...results)).toBe(text);
	});

	it('picks the English form', () => {
		document.documentElement.lang = 'en';
		expect(count(1, ...results)).toBe('1 result');
		expect(count(2, ...results)).toBe('2 results');
	});
});

describe('chooseLocale', () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it('remembers the choice for the server and reloads', () => {
		const reload = vi.fn();
		vi.stubGlobal('location', { protocol: 'http:', reload });
		chooseLocale('en');
		expect(document.cookie).toContain('doctorine_lang=en');
		expect(reload).toHaveBeenCalledOnce();
	});
});

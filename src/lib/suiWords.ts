import { setWords } from '@smykla-skalski/sui';
import type { Locale } from './i18n';

type Word = string | ((...parts: string[]) => string);

const words: Record<string, Record<Locale, Word>> = {
	'AppShell.label': { pl: 'Nawigacja', en: 'Navigation' },
	'AppShell.menuLabel': { pl: 'Menu', en: 'Menu' },
	'SideNav.pagesLabel': { pl: (title) => `Strony ${title}`, en: (title) => `${title} pages` },
	'SideNav.closeLabel': { pl: 'Zamknij nawigację', en: 'Close navigation' },
	'SideNav.collapseLabel': { pl: 'Zwiń', en: 'Collapse' },
	'SideNav.expandLabel': { pl: 'Rozwiń', en: 'Expand' },
	'SkipLink.label': { pl: 'Przejdź do treści', en: 'Skip to content' },
	'Modal.closeLabel': { pl: 'Zamknij', en: 'Close' },
	'ConfirmDialog.cancelLabel': { pl: 'Anuluj', en: 'Cancel' },
	'ConfirmDialog.closeLabel': { pl: 'Zamknij', en: 'Close' },
	'ConfirmDialog.failedLabel': {
		pl: () => 'Nie udało się tego zrobić, więc nic się nie zmieniło',
		en: () => 'That could not be done, so nothing changed'
	},
	'Field.requiredLabel': { pl: 'Wymagane', en: 'Required' },
	'CheckList.requiredLabel': { pl: 'Wymagane', en: 'Required' },
	'CheckList.requiredMessage': {
		pl: 'Wybierz co najmniej jedną opcję',
		en: 'Choose at least one option'
	},
	'ChoiceCards.requiredLabel': { pl: 'Wymagane', en: 'Required' },
	'SearchField.clearLabel': { pl: 'Wyczyść wyszukiwanie', en: 'Clear the search' },
	'Select.promptLabel': { pl: 'Wybierz opcję', en: 'Choose an option' },
	'ErrorState.retryLabel': { pl: 'Spróbuj ponownie', en: 'Try again' },
	'ErrorState.retryingLabel': { pl: 'Ponawiam próbę…', en: 'Trying again…' },
	'FactList.missingLabel': { pl: 'Brak', en: 'Not set' },
	'Callout.warningLabel': { pl: 'Uwaga:', en: 'Warning:' },
	'Callout.decisionLabel': { pl: 'Wymaga decyzji:', en: 'Needs your decision:' },
	'ThemeSwitch.label': { pl: 'Motyw', en: 'Theme' },
	'ThemeSwitch.lightLabel': { pl: 'Jasny', en: 'Light' },
	'ThemeSwitch.darkLabel': { pl: 'Ciemny', en: 'Dark' },
	'ThemeSwitch.systemLabel': { pl: 'Systemowy', en: 'System' },
	'Toaster.dismissLabel': { pl: 'Zamknij', en: 'Dismiss' },
	'Toaster.label': { pl: 'Powiadomienia', en: 'Notifications' },
	'CopyButton.label': { pl: 'Kopiuj', en: 'Copy' },
	'CopyButton.copiedLabel': { pl: 'Skopiowano', en: 'Copied' },
	'CopyButton.failedLabel': { pl: 'Nie udało się skopiować', en: 'Copy failed' },
	'Link.externalLabel': { pl: '(otwiera inną stronę)', en: '(opens another site)' },
	'SettingList.loadingLabel': { pl: 'Wczytuję ustawienia…', en: 'Loading the settings…' },
	'SettingList.failedTitle': {
		pl: 'Nie udało się wczytać ustawień',
		en: 'The settings could not load'
	},
	'SettingRow.pendingLabel': { pl: 'Zapisuję…', en: 'Saving…' },
	'SettingRow.unsavedLabel': { pl: 'Niezapisane', en: 'Unsaved' },
	'Skeleton.label': { pl: 'Wczytuję…', en: 'Loading…' },
	'Skeleton.loadedLabel': { pl: 'Wczytano', en: 'Loaded' },
	'Skeleton.slowLabel': { pl: 'Nadal wczytuję', en: 'Still loading' },
	'Skeleton.slowDescription': {
		pl: 'To trwa dłużej niż zwykle',
		en: 'This is taking longer than usual'
	},
	'Pill.dotLabel': { pl: 'teraz', en: 'now' },
	'Pill.liveLabel': { pl: 'na żywo', en: 'live' }
};

/**
 * Sets the words SUI components draw themselves. Every key is written for both languages,
 * because the server keeps one word table across requests.
 */
export function useWords(locale: Locale) {
	setWords(Object.fromEntries(Object.entries(words).map(([key, word]) => [key, word[locale]])));
}

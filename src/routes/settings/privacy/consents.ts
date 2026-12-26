import { purposeName, type Grant } from '$lib/deviceSync';
import { tr } from '$lib/i18n';

export type HistoryChoice = 'new' | 'all';
export type Consent = Grant & { history?: HistoryChoice };

type Words = { name: string; why?: string };
export type Row = Words & { consent: Consent };
export type Group = { key: string; title: string; description?: string; rows: Row[] };

export const keyOf = ({ source, purpose }: Consent) => `${source}/${purpose}`;

type Topic = Omit<Group, 'rows'> & { rows: Record<string, Words> };

const uploads = (words: Record<string, string>): Record<string, Words> =>
	Object.fromEntries(
		Object.entries(words).map(([purpose, why]) => [
			`device/${purpose}`,
			{ name: purposeName(purpose), why }
		])
	);

function topics(): Topic[] {
	return [
		{
			key: 'journal',
			title: tr('Dziennik', 'Journal'),
			rows: {
				'doctorine/journal': {
					name: tr('Wpisy w dzienniku', 'Journal entries'),
					why: tr(
						'Zapisuje samopoczucie, drzemki, posiłki i inne wpisy, które dodajesz',
						'Saves how you feel, naps, meals and other entries you add'
					)
				},
				'doctorine/sensitive': {
					name: tr('Pytanie o libido', 'Libido rating'),
					why: tr(
						'Dodaje jedną ocenę do wpisu, tylko w Doctorine',
						'Adds one rating to an entry, only in Doctorine'
					)
				},
				'telegram/reporting': {
					name: tr('Oceny z Telegrama w raportach', 'Telegram ratings in reports'),
					why: tr(
						'Dodaje oceny i godziny odpowiedzi do osi czasu, a odpowiedzi z rozpoznanych ankiet także do porównań. Wymaga obu zgód na wpisy. Wyłączenie ukrywa te dane w raportach i nie przerywa zapisywania.',
						'Adds ratings and times to the timeline and verified interview answers to comparisons. Both journal permissions must be on. Turning this off hides these data in reports and keeps recording unchanged.'
					)
				},
				'telegram/journal': {
					name: tr('Wpisy z Telegrama', 'Entries from Telegram'),
					why: tr(
						'Zapisuje oceny od 1 do 5 i zdarzenia z przycisków, nigdy tekst',
						'Saves ratings from 1 to 5 and events from buttons, never text'
					)
				}
			}
		},
		{
			key: 'garmin',
			title: tr('Zegarek Garmin', 'Garmin watch'),
			description: tr(
				'Zwykłe pomiary z zegarka zapisują się niezależnie od tych zgód',
				'Regular watch readings are saved either way'
			),
			rows: {
				'garmin-personal/context': {
					name: tr('Godziny snu i rodzaj treningu', 'Sleep times and workout type'),
					why: tr(
						'Zapisuje czas lokalny snu i treningów oraz rodzaj aktywności',
						'Saves the local time of sleep and workouts and the kind of activity'
					)
				},
				'garmin-personal/extended': {
					name: tr('Stres, regeneracja i trening', 'Stress, recovery and training'),
					why: tr(
						'Zapisuje stres, zmiany Body Battery oraz czas i efekt treningów',
						'Saves stress, Body Battery changes, workout time and training effect'
					)
				}
			}
		},
		{
			key: 'home',
			title: tr('Dom', 'Home'),
			description: tr(
				'Dane z Home Assistant. Sama zgoda jeszcze niczego nie pobiera',
				'Data from Home Assistant. Consent alone collects nothing yet'
			),
			rows: {
				'home-assistant/presence': {
					name: tr('Obecność w domu', 'Presence at home'),
					why: tr(
						'Zapisuje, czy jesteś w domu, bez adresu i położenia',
						'Saves whether you are home, without an address or location'
					)
				},
				'home-assistant/temperature': {
					name: tr('Temperatura w domu', 'Indoor temperature'),
					why: tr('Zapisuje odczyty czujnika w °C', 'Saves sensor readings in °C')
				},
				'home-assistant/humidity': {
					name: tr('Wilgotność w domu', 'Indoor humidity'),
					why: tr('Zapisuje odczyty czujnika w procentach', 'Saves sensor readings in percent')
				},
				'home-assistant/light': {
					name: tr('Światło w domu', 'Indoor light'),
					why: tr('Zapisuje odczyty czujnika w luksach', 'Saves sensor readings in lux')
				}
			}
		},
		{
			key: 'outdoors',
			title: tr('Pogoda i powietrze', 'Weather and air'),
			description: tr(
				'Dane z Open-Meteo. Sama zgoda jeszcze niczego nie wysyła',
				'Data from Open-Meteo. Consent alone sends nothing yet'
			),
			rows: {
				'open_meteo/weather': {
					name: tr('Pogoda i słońce', 'Weather and sunshine'),
					why: tr(
						'Zapisuje temperaturę, ciśnienie powietrza, chmury i słońce w okolicy',
						'Saves temperature, air pressure, clouds and sunshine in your area'
					)
				},
				'open_meteo/air': {
					name: tr('Powietrze i pyłki', 'Air and pollen'),
					why: tr(
						'Zapisuje pył w powietrzu i pyłki w okolicy',
						'Saves dust and pollen in your area'
					)
				}
			}
		},
		{
			key: 'computer',
			title: tr('Komputer i aplikacje', 'Computer and apps'),
			description: tr(
				'Aplikacje wysyłają tylko liczby, bez tytułów i treści',
				'The apps send numbers only, without titles or content'
			),
			rows: uploads({
				calendar: tr(
					'Zapisuje liczbę spotkań, zajęty czas i dni wolne',
					'Saves the number of meetings, busy time and days off'
				),
				work: tr(
					'Zapisuje czas aktywności, przerwy i zmiany aplikacji',
					'Saves active time, breaks and app switches'
				),
				reading: tr(
					'Zapisuje czas i liczbę sesji czytania',
					'Saves reading time and the number of sessions'
				),
				photography: tr(
					'Zapisuje liczbę zdjęć, importów i edycji oraz czas pracy',
					'Saves the number of photos, imports and edits, and time spent'
				),
				music: tr(
					'Zapisuje czas słuchania oraz liczbę odtworzeń i pominięć',
					'Saves listening time and the number of plays and skips'
				),
				nutrition: tr(
					'Zapisuje kalorie, białko, żelazo, wapń i witaminę D',
					'Saves calories, protein, iron, calcium and vitamin D'
				),
				movies: tr(
					'Zapisuje liczbę zaobserwowanych odtworzeń i czas oglądania',
					'Saves the number of observed playbacks and watching time'
				),
				pressure: tr(
					'Zapisuje każdy pomiar ciśnienia i tętna z pliku ciśnieniomierza',
					'Saves each pressure and pulse reading from the monitor’s file'
				)
			})
		},
		{
			key: 'phone',
			title: tr('Telefon', 'Phone'),
			description: tr('Dane ze Zdrowia Apple na iPhonie', 'Data from Apple Health on an iPhone'),
			rows: uploads({
				healthkit_steps: tr('Zapisuje liczbę kroków z dnia', 'Saves the daily step count'),
				healthkit_sleep: tr('Zapisuje, ile trwał sen', 'Saves how long you slept'),
				healthkit_resting_heart_rate: tr(
					'Zapisuje ostatni pomiar dnia',
					'Saves the last reading of the day'
				),
				healthkit_weight: tr('Zapisuje każdy pomiar masy ciała', 'Saves each weight reading'),
				healthkit_blood_pressure: tr(
					'Zapisuje każdy pomiar ciśnienia, bez tętna',
					'Saves each pressure reading, without pulse'
				)
			})
		}
	];
}

/** Sorts the server's consents into topics. A consent this page does not know yet comes last. */
export function consentGroups(consents: Consent[]): Group[] {
	const saved = new Map(consents.map((consent) => [keyOf(consent), consent]));
	const groups: Group[] = topics().map(({ rows, ...topic }) => ({
		...topic,
		rows: Object.entries(rows).flatMap(([key, words]) => {
			const consent = saved.get(key);
			saved.delete(key);
			return consent ? [{ ...words, consent }] : [];
		})
	}));
	const others = [...saved.values()].map((consent) => ({
		name: `${consent.source} · ${consent.purpose}`,
		consent
	}));
	groups.push({ key: 'other', title: tr('Inne', 'Other'), rows: others });
	return groups.filter(({ rows }) => rows.length);
}

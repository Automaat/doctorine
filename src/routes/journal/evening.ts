import { tr } from '$lib/i18n';
import type { Entry, Evening } from './journal';

export function extraScales(): Record<string, string> {
	return {
		involvement: tr('Zaangażowanie w zajęcia', 'Engagement in activities'),
		satisfaction: tr('Satysfakcja', 'Satisfaction'),
		tension: tr('Napięcie psychiczne', 'Mental tension'),
		mood_change: tr('Zmienność nastroju', 'Mood changes')
	};
}

export function options(): Record<'emotions' | 'signals' | 'influences', Record<string, string>> {
	return {
		emotions: {
			joy: tr('Radość', 'Joy'),
			calm: tr('Spokój', 'Calm'),
			excitement: tr('Ekscytacja', 'Excitement'),
			indifference: tr('Obojętność', 'Indifference'),
			boredom: tr('Znudzenie', 'Boredom'),
			emptiness: tr('Pustka', 'Emptiness'),
			sadness: tr('Smutek', 'Sadness'),
			anxiety: tr('Lęk', 'Anxiety'),
			frustration: tr('Frustracja', 'Frustration'),
			anger: tr('Złość', 'Anger'),
			overwhelm: tr('Przytłoczenie', 'Overwhelm'),
			other: tr('Inna lub trudno określić', 'Other or unsure')
		},
		signals: {
			racing: tr('Gonitwa myśli', 'Racing thoughts'),
			hyperfocus: tr('Hiperfokus', 'Hyperfocus'),
			switching: tr('Trudno było się oderwać', 'Difficulty switching tasks'),
			impulsivity: tr('Impulsywne decyzje', 'Impulsive decisions'),
			confidence: tr('Nietypowa pewność siebie', 'Unusual confidence'),
			motivation: tr('Brak motywacji', 'Low motivation'),
			anhedonia: tr('Trudno było poczuć przyjemność', 'Difficulty feeling pleasure'),
			apathy: tr('Apatia', 'Apathy'),
			worry: tr('Natłok zmartwień', 'Persistent worries'),
			none: tr('Nic szczególnego', 'Nothing unusual')
		},
		influences: {
			work: tr('Praca', 'Work'),
			relationships: tr('Relacje', 'Relationships'),
			health: tr('Zdrowie', 'Health'),
			sleep: tr('Sen', 'Sleep'),
			exercise: tr('Ruch', 'Exercise'),
			hobby: tr('Hobby', 'Hobbies'),
			chores: tr('Obowiązki', 'Chores'),
			events: tr('Wydarzenia losowe', 'Unexpected events'),
			thoughts: tr('Własne myśli', 'My thoughts'),
			other: tr('Inne lub trudno określić', 'Other or unsure')
		}
	};
}

export function eveningDetails(e: Evening) {
	const labels = options();
	return (['emotions', 'signals', 'influences'] as const).flatMap((group) =>
		(e[group] ?? []).map((key) => labels[group][key])
	);
}

// Withdrawn entries cannot be revised. Concurrent first saves share the same next ID.
export function eveningState(day: string, history: Entry[]) {
	const prefix = 'evening.' + day + '.';
	const own = history.filter((e) => e.source === 'doctorine' && e.client_id.startsWith(prefix));
	const withdrawn = new Set(own.filter((e) => e.withdrawn).map((e) => e.client_id));
	const existing = own
		.filter((e) => e.evening && !withdrawn.has(e.client_id))
		.sort((a, b) => b.revision - a.revision)[0];
	return { existing, clientID: existing?.client_id ?? prefix + withdrawn.size };
}

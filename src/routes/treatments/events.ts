import { tr } from '$lib/i18n';
import type { TreatmentEvent } from '$lib/types';

export function kindName(kind: TreatmentEvent['kind']) {
	const names: Record<TreatmentEvent['kind'], string> = {
		start: tr('Rozpoczęcie', 'Start'),
		change: tr('Zmiana', 'Change'),
		stop: tr('Zakończenie', 'Stop')
	};
	return names[kind];
}

/** Puts the newest event first. Events without a date stand at the end, newest record first. */
export function newestFirst(events: TreatmentEvent[]) {
	return events.toSorted(
		(left, right) =>
			(right.effective_on ?? '').localeCompare(left.effective_on ?? '') || right.id - left.id
	);
}

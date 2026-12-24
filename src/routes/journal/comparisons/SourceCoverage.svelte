<script module lang="ts">
	import { tr } from '$lib/i18n';

	/** Names the source behind a comparison. */
	export function comparisonSource(source: string): string {
		const names: Record<string, string> = {
			nutrition: tr('Zapisane posiłki', 'Logged meals'),
			pressure: tr('Ciśnieniomierz', 'Blood pressure monitor'),
			work: tr('Praca przy komputerze', 'Computer work'),
			calendar: tr('Kalendarz', 'Calendar'),
			reading: tr('Czytanie', 'Reading'),
			photography: tr('Fotografia', 'Photography'),
			music: tr('Muzyka', 'Music'),
			movies: tr('Czas oglądania', 'Viewing time'),
			temperature: tr('Temperatura w domu', 'Home temperature'),
			humidity: tr('Wilgotność w domu', 'Home humidity'),
			light: tr('Światło w domu', 'Home light'),
			weather: tr('Pogoda', 'Weather'),
			air: tr('Jakość powietrza', 'Air quality')
		};
		return names[source] ?? tr('Dane źródłowe', 'Source data');
	}
</script>

<script lang="ts">
	import { FactList } from '@smykla-skalski/sui';
	import PlaybackSummary from './PlaybackSummary.svelte';
	import type { SourceDays } from '$lib/comparisons';

	let { days, question }: { days: SourceDays; question: string } = $props();
	const total = $derived(days.complete + days.partial + days.missing);
	const rolling = $derived(['work_energy', 'work_interest', 'work_sleep'].includes(question));
	const recordedOnly = $derived(
		['reading_regularity', 'movie_playbacks', 'nutrition_energy'].includes(question)
	);
	const covered = $derived(days.complete > 0 || days.partial > 0);

	const caution = $derived.by(() => {
		if (rolling)
			return tr(
				'Każda suma obejmuje trzy kolejne dni bez zmiany strefy czasowej. Czas przy komputerze może obejmować hobby, a pochłonięcie ocenia się osobno w dzienniku.',
				'Each total covers three consecutive days without a time zone change. Computer time can include hobbies, and absorption is rated separately in the journal.'
			);
		if (days.source === 'work')
			return tr(
				'Zmiana aplikacji może być częścią zadania, a przerwa nie musi oznaczać odpoczynku.',
				'Switching apps can be part of a task, and a break need not mean rest.'
			);
		if (days.source === 'calendar')
			return tr(
				'Nakładające się spotkania liczymy raz. Kalendarz nie potwierdza udziału w spotkaniu.',
				'Overlapping meetings count once. A calendar does not confirm that you attended.'
			);
		if (days.source === 'nutrition')
			return tr(
				'Porównujemy zapisane posiłki. Dziennik może być niepełny. Próg nie jest celem żywieniowym.',
				'We compare logged meals. Records can be incomplete. The cutoff is not a dietary target.'
			);
		if (days.source === 'pressure')
			return tr(
				'Średnie z odczytów ciśnieniomierza. Pory pomiarów mogą się różnić. Progi służą wyłącznie do porównań.',
				'Monitor averages can reflect different measurement times. Cutoffs only define comparison groups.'
			);
		if (question === 'reading_regularity')
			return tr(
				'Potrzeba zapisów w pierwszym i ostatnim dniu tygodniowego okresu. Liczymy tylko dni z odnotowanym czytaniem. Brak zapisu nie oznacza braku czytania.',
				'The first and last days of the seven-day window need records. We count dates with recorded reading. Missing records do not mean you did not read.'
			);
		if (question === 'movie_playbacks')
			return tr(
				'Porównujemy liczbę zaobserwowanych odtworzeń. Ten sam film może być liczony kilka razy.',
				'We compare observed playback counts. One film can count more than once.'
			);
		if (days.source === 'movies')
			return tr(
				'Porównujemy czas oglądania. Liczba odtworzeń nie mówi, ile było różnych filmów.',
				'We compare viewing time. The number of plays does not say how many different films there were.'
			);
		if (days.source === 'photography')
			return tr(
				'Czas zmierzony i szacowany liczymy osobno, bo mogą obejmować te same minuty.',
				'Measured and estimated time stay separate, because they can cover the same minutes.'
			);
		if (['temperature', 'humidity', 'light'].includes(days.source))
			return tr(
				'Średnia obejmuje zmierzony sen i należy do dnia pobudki. Warunki w domu nie potwierdzają, że ktoś w nim był.',
				'The mean covers measured sleep and belongs to the day you woke up. Home readings do not confirm that anyone was there.'
			);
		if (['weather', 'air'].includes(days.source))
			return tr(
				'Średnia dobowa opisuje warunki na zewnątrz. Nie wiadomo, ile czasu spędzono na dworze.',
				'The daily mean describes outdoor conditions. It does not say how long you spent outside.'
			);
		return tr(
			'Różne aktywności mogą przypadać na ten sam czas, więc nie sumujemy ich między źródłami.',
			'Different activities can share the same time, so we never add them across sources.'
		);
	});
</script>

<div class="grid gap-3">
	<h4 class="font-semibold">
		{question === 'movie_playbacks'
			? tr('Zaobserwowane odtworzenia', 'Observed playbacks')
			: comparisonSource(days.source)}
	</h4>
	{#if days.source === 'movies'}<PlaybackSummary {days} />{/if}
	<FactList
		facts={[
			{ label: tr('Pełne dni', 'Full days'), value: `${days.complete}/${total}` },
			{ label: tr('w tym z zerem', 'of them zero'), value: String(days.zero) },
			{ label: tr('Częściowe', 'Partial'), value: String(days.partial) },
			{ label: tr('Bez danych', 'No data'), value: String(days.missing) },
			...(days.excluded
				? [{ label: tr('Pominięte pełne dni', 'Full days left out'), value: String(days.excluded) }]
				: []),
			...(days.offset_changes
				? [
						{
							label: tr('Zmiany strefy czasowej', 'Time zone changes'),
							value: String(days.offset_changes)
						}
					]
				: [])
		]}
	/>
	<p class="text-sm text-secondary">
		{#if covered}
			{#if recordedOnly}
				{tr(
					'Do grup trafiają także częściowe zapisy bez sprzecznych danych.',
					'Groups include partial records without conflicting data.'
				)}
			{:else}
				{tr(
					'Do grup trafiają tylko pełne dni bez sprzecznych danych.',
					'Only full days without conflicting data enter a group.'
				)}
			{/if}
			{caution}
			{#if question === 'work_sleep'}
				{tr(
					'Pomijamy dni bez własnej średniej snu i takie, które nie spełniają obu warunków jednej grupy.',
					'Days without your own sleep average, or that meet only one condition of a group, are left out.'
				)}
			{/if}
		{:else}
			{tr(
				'Sprawdź zgodę na to źródło i zakres dat. Ten raport nie pobiera nowych danych.',
				'Check the consent for this source and the dates. This report fetches no new data.'
			)}
		{/if}
	</p>
</div>

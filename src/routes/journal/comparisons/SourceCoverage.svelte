<script module lang="ts">
	export type SourceDays = {
		source: string;
		complete: number;
		zero: number;
		partial: number;
		missing: number;
		excluded: number;
		offset_changes: number;
	};

	const labels: Record<string, string> = {
		work: 'Pomiar aktywności na komputerze',
		calendar: 'Kalendarz',
		reading: 'Czytanie',
		photography: 'Fotografia',
		music: 'Muzyka',
		movies: 'Czas oglądania',
		temperature: 'Home Assistant · temperatura',
		humidity: 'Home Assistant · wilgotność',
		light: 'Home Assistant · światło',
		weather: 'Open-Meteo · pogoda',
		air: 'Open-Meteo · powietrze'
	};
</script>

<script lang="ts">
	let { days, question }: { days: SourceDays; question: string } = $props();
	const total = $derived(days.complete + days.partial + days.missing);
	const rolling = $derived(['work_energy', 'work_interest', 'work_sleep'].includes(question));
</script>

<div class="space-y-2 border-t border-line pt-3 text-sm tabular-nums">
	<p class="font-medium">
		{labels[days.source] ?? 'Dane źródłowe'} · pełne dni {days.complete}/{total}
	</p>
	{#if total > 0}
		<div class="flex h-1.5 overflow-hidden rounded-full bg-inset" aria-hidden="true">
			<div class="bg-accent" style:width={`${(100 * days.complete) / total}%`}></div>
			<div class="bg-warning" style:width={`${(100 * days.partial) / total}%`}></div>
		</div>
	{/if}
	<p>W tym z wartością zero {days.zero} · Częściowe {days.partial} · Brak danych {days.missing}</p>
	{#if days.excluded || days.offset_changes}
		<p>
			Wykluczone z pełnych dni {days.excluded} · Zmiany przesunięcia UTC w źródle {days.offset_changes}
		</p>
	{/if}
	{#if days.complete === 0 && days.partial === 0}
		<p class="text-secondary">
			Sprawdź zgodę na to źródło i zakres dat. Raport nie pobiera nowych danych.
		</p>
	{:else}
		<details class="text-secondary">
			<summary class="cursor-pointer">Jak liczymy dni z tego źródła?</summary>
			<p class="mt-2">
				Liczymy lokalne daty źródła. Tylko pełne dni mogą trafić do grup. Pomijamy dni z konfliktem
				i brakiem danych potrzebnych do porównania.
			</p>
			{#if rolling}
				<p>
					Każda suma obejmuje trzy kolejne dni bez zmiany przesunięcia UTC. W parze rezerwujemy też
					dwa dni poprzedzające początek serii. Czas przy komputerze może obejmować hobby.
					Pochłonięcie ocenia się osobno w dzienniku.
				</p>
				{#if question === 'work_sleep'}<p>
						Pomijamy dni bez własnej średniej snu oraz dni, które nie spełniają obu warunków jednej
						grupy.
					</p>{/if}
			{:else if days.source === 'work'}
				<p>
					Zmiana aplikacji może być częścią zadania. Przerwa w aktywności nie musi oznaczać
					odpoczynku.
				</p>
			{:else if days.source === 'calendar'}
				<p>
					Nakładające się spotkania zajmują czas tylko raz. Kalendarz nie potwierdza udziału w
					spotkaniu.
				</p>
			{:else if days.source === 'movies'}
				<p>
					Porównujemy zapisany czas oglądania. Liczba odtworzeń nie określa liczby różnych filmów.
				</p>
			{:else if days.source === 'photography'}
				<p>Czas zmierzony i szacowany analizujemy osobno. Mogą obejmować te same minuty.</p>
			{:else if ['temperature', 'humidity', 'light'].includes(days.source)}
				<p>
					Średnią liczymy w zmierzonym przedziale snu, dla daty pobudki. Pomijamy luki i nakładające
					się serie czujników. Warunki w domu nie potwierdzają obecności.
				</p>
			{:else if ['weather', 'air'].includes(days.source)}
				<p>
					Średnia dobowa opisuje warunki na zewnątrz. Nie wiadomo, ile czasu spędzono w tych
					warunkach.
				</p>
			{:else}
				<p>Różne aktywności mogą przypadać na ten sam czas. Nie sumujemy ich między źródłami.</p>
			{/if}
		</details>
	{/if}
</div>

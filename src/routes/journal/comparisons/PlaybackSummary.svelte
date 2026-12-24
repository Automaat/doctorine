<script lang="ts">
	import { tr } from '$lib/i18n';
	import type { SourceDays } from '$lib/comparisons';
	let { days }: { days: SourceDays } = $props();
</script>

{#if days.observed_playbacks !== undefined || days.observed_seconds !== undefined}
	<p>
		{tr('Zaobserwowane odtworzenia', 'Observed playbacks')} · {days.observed_playbacks ?? '—'}
		· {tr('Czas oglądania', 'Viewing time')} · {days.observed_seconds === undefined
			? '—'
			: days.observed_seconds + ' s'}
		{#if days.partial || days.missing}
			· {tr('częściowe dane', 'partial coverage')}
		{/if}
		· {tr('Liczba różnych filmów jest nieznana.', 'The number of distinct films is unknown.')}
	</p>
{/if}

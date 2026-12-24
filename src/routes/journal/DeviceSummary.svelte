<script lang="ts">
	import { Button, FactLine } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { formatNumber, formatMinutes } from '$lib/format';
	import { tr } from '$lib/i18n';
	import type { Reading } from '../weekly/review';

	let { day }: { day: string } = $props();
	let pending = $state(false);
	let summary = $state<string[]>();

	async function show() {
		pending = true;
		try {
			const rows = await api.get<Reading[]>('/api/measurements/daily', {
				query: { from: day, to: day, metrics: 'sleep,sleep_score' }
			});
			summary = rows.flatMap((row) => {
				if (row.day !== day || row.room_id || !Number.isFinite(row.value)) return [];
				if (row.metric === 'sleep' && row.definition === 'total' && row.unit === 'min')
					return [`${tr('Sen', 'Sleep')} ${formatMinutes(row.value)}`];
				if (
					row.metric === 'sleep_score' &&
					row.definition === 'garmin_overall' &&
					row.unit === 'score'
				)
					return [`${tr('Ocena snu', 'Sleep score')} ${formatNumber(row.value)}`];
				return [];
			});
		} catch {
			summary = [];
		} finally {
			pending = false;
		}
	}
</script>

<!--
@component
The night a device measured, shown only when asked for, after the reader rated the morning.
-->
<div class="mt-3" role="status">
	{#if summary?.length}
		<FactLine>
			<span class="text-secondary">{tr('Z zegarka', 'From your watch')}</span>
			{#each summary as line (line)}<span>{line}</span>{/each}
		</FactLine>
	{:else if summary}
		<p class="text-secondary">
			{tr('Zegarek nie zapisał snu z tej nocy', 'Your watch has no sleep for this night')}
		</p>
	{:else}
		<Button loading={pending} onclick={show}
			>{tr('Pokaż sen z zegarka', 'Show sleep from your watch')}</Button
		>
	{/if}
</div>

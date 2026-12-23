<script lang="ts">
	import { Button } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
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
					return ['Sleep duration · ' + row.value + ' min'];
				if (
					row.metric === 'sleep_score' &&
					row.definition === 'garmin_overall' &&
					row.unit === 'score'
				)
					return ['Sleep score · ' + row.value];
				return [];
			});
		} catch {
			summary = [];
		} finally {
			pending = false;
		}
	}
</script>

<div class="space-y-2">
	{#if summary}
		{#each summary as line}<p>{line}</p>{:else}<p role="status">
				No device summary available for this day.
			</p>{/each}
		<Button onclick={() => (summary = undefined)}>Hide device summary</Button>
	{:else}
		<Button disabled={pending} onclick={show}>Show device summary</Button>
	{/if}
</div>

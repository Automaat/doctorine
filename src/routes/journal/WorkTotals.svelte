<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, FormError, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { observedStreak, workMetrics, workRange, type WorkDay } from './workTotals';

	let { day }: { day: string } = $props();
	let days = $state<WorkDay[]>([]);
	let busy = $state(true);
	let failed = $state(false);
	const current = $derived(days.find((row) => row.day === day && !row.withdrawn));
	const streak = $derived(observedStreak(days, day));
	const controller = new AbortController();

	onMount(() => {
		void refresh();
		return () => controller.abort();
	});

	async function refresh() {
		busy = true;
		failed = false;
		days = [];
		try {
			days = await api.get<WorkDay[]>('/api/sync/aggregates', {
				query: workRange(day),
				signal: controller.signal
			});
		} catch {
			failed = true;
		} finally {
			busy = false;
		}
	}
</script>

<Section title="Work and hobbies">
	<div class="space-y-3 text-sm">
		{#if busy}
			<p role="status">Loading device totals…</p>
		{:else if failed}
			<FormError message="Device totals unavailable. Try refreshing." />
		{:else if current}
			<p>Device · {current.coverage === 'complete' ? 'Complete' : 'Partial'} coverage · {day}</p>
			<dl class="grid grid-cols-2 gap-3 sm:grid-cols-3">
				{#each workMetrics(current) as [label, value]}
					<div>
						<dt class="text-secondary">{label}</dt>
						<dd class="font-semibold tabular-nums">{value}</dd>
					</div>
				{/each}
				<div>
					<dt class="text-secondary">Consecutive intense days</dt>
					<dd class="font-semibold">
						{streak === null ? 'Unavailable' : streak === 31 ? '31+' : streak}
					</dd>
				</div>
			</dl>
			<p class="text-secondary">
				Start and finish are elapsed hours, minutes and seconds from local midnight. Durations use
				the same units. Intense days have at least 8 observed active hours, including selected
				hobbies. Missing days end the count. Partial totals are lower bounds.
			</p>
		{:else}
			<p>No device totals for this day.</p>
		{/if}
		<Button disabled={busy} onclick={refresh}>Refresh work totals</Button>
	</div>
</Section>

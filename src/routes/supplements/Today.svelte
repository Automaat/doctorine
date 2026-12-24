<script lang="ts">
	import { Button, ErrorState, Modal, Section } from '@smykla-skalski/sui';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import type { Day } from '$lib/supplements';
	import DayPlan from './DayPlan.svelte';
	import Preview from './Preview.svelte';
	import { readDays } from './preview';

	let { today }: { today: string } = $props();

	let day = $state<Day>();
	let failed = $state(false);
	let attempt = $state(0);
	let looking = $state(false);

	$effect(() => {
		day = undefined;
		failed = false;
		return read(today, attempt);
	});

	/** `attempt` only makes a retry a new read. */
	function read(from: string, _attempt: number) {
		return readDays(from, (days) => {
			day = days?.[0];
			failed = !days;
		});
	}
</script>

<Section title={tr('Dziś', 'Today')} description={formatDate(today, 'weekday')}>
	{#snippet actions()}
		<Button onclick={() => (looking = true)}>{tr('Kolejne dni', 'Coming days')}</Button>
	{/snippet}
	{#if failed}
		<ErrorState
			title={tr('Nie udało się wczytać planu', 'The schedule could not load')}
			description={tr('Reszta strony działa normalnie', 'The rest of the page still works')}
			onretry={() => (attempt += 1)}
		/>
	{:else if day}
		<DayPlan {day} />
	{:else}
		<p class="text-secondary">{tr('Wczytuję plan…', 'Loading schedule…')}</p>
	{/if}
</Section>

<Modal
	bind:open={looking}
	size="wide"
	title={tr('Plan na kolejne dni', 'Schedule for the coming days')}
>
	{#if looking}<Preview />{/if}
</Modal>

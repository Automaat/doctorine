<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, Disclosure, ErrorState, FactList, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { count, tr } from '$lib/i18n';
	import { observedStreak, workMetrics, workRange, type WorkDay } from './workTotals';

	let { day }: { day: string } = $props();
	let days = $state<WorkDay[]>([]);
	let busy = $state(true);
	let failed = $state(false);
	const current = $derived(days.find((row) => row.day === day && !row.withdrawn));
	const metrics = $derived(current && workMetrics(current));
	const streak = $derived(observedStreak(days, day));
	const intense = $derived.by(() => {
		if (streak === null) return null;
		if (streak === 31) return tr('co najmniej 31 dni', 'at least 31 days');
		return count(streak, ['dzień', 'dni', 'dni'], ['day', 'days']);
	});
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

{#snippet reload()}
	<Button
		tone="ghost"
		disabled={busy}
		aria-label={tr('Odśwież pracę i hobby', 'Refresh work and hobbies')}
		onclick={refresh}>{tr('Odśwież', 'Refresh')}</Button
	>
{/snippet}

<Section
	title={tr('Praca i hobby', 'Work and hobbies')}
	description={current?.coverage === 'partial'
		? tr(
				'Zapisano tylko część dnia, więc to wartości minimalne',
				'Only part of the day was recorded, so these are minimums'
			)
		: undefined}
	actions={reload}
>
	{#if busy}
		<p role="status" class="text-secondary">{tr('Wczytuję…', 'Loading…')}</p>
	{:else if failed}
		<ErrorState
			title={tr('Nie udało się wczytać danych z komputera', 'Computer totals could not load')}
			description={tr('Spróbuj odświeżyć za chwilę', 'Try refreshing in a moment')}
			onretry={refresh}
		/>
	{:else if metrics}
		<FactList facts={metrics.main} />
		<div class="mt-3">
			<Disclosure summary={tr('Więcej liczb', 'More figures')}>
				<div class="grid max-w-prose gap-4">
					<FactList
						layout="rows"
						facts={[
							...metrics.more,
							{ label: tr('Intensywne dni z rzędu', 'Intense days in a row'), value: intense }
						]}
						missingLabel={tr('brak danych', 'no data')}
					/>
					<p class="text-sm text-secondary">
						{tr(
							'Intensywny dzień to co najmniej 8 godzin aktywności, razem z wybranym hobby. Dzień bez danych kończy serię.',
							'An intense day has at least 8 active hours, including chosen hobbies. A day without data ends the run.'
						)}
					</p>
				</div>
			</Disclosure>
		</div>
	{:else}
		<p class="text-secondary">{tr('Brak danych z tego dnia', 'No totals for this day')}</p>
	{/if}
</Section>

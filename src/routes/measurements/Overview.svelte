<script lang="ts">
	import {
		ActionMenu,
		Button,
		Disclosure,
		EmptyState,
		ErrorState,
		Link,
		Section
	} from '@smykla-skalski/sui';
	import { goto, invalidate } from '$app/navigation';
	import { relativeDay } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { measure, measureText, metricName } from '$lib/metrics';
	import MetricTile from '$lib/ui/MetricTile.svelte';
	import Page from '$lib/ui/Page.svelte';
	import { groups } from './groups';
	import { history, summary, type Sample } from './history';

	let { today, range, rows }: { today: string; range: { days: string[] }; rows: Sample[] | null } =
		$props();

	const all = $derived(
		groups().map(({ title, items }) => ({
			title,
			items: items.map((selected) => ({
				metric: selected[0],
				unit: selected[2],
				...summary(history(range.days, selected, rows ?? []), selected, today)
			}))
		}))
	);
	const recent = $derived(
		all
			.map(({ title, items }) => ({ title, items: items.filter(({ latest }) => latest) }))
			.filter(({ items }) => items.length)
	);
	const silent = $derived(all.flatMap(({ items }) => items.filter(({ latest }) => !latest)));
</script>

<Page
	title={tr('Pomiary', 'Measurements')}
	description={recent.length
		? tr(
				'Ostatnie 30 dni. Pod wartością średnia z tego okresu',
				'The last 30 days, with the average of that time below each value'
			)
		: undefined}
>
	{#snippet actions()}
		<ActionMenu
			tone="signal"
			align="end"
			items={[
				{ label: tr('Masa ciała', 'Weight'), onselect: () => goto('/weights?add') },
				{ label: tr('Ciśnienie', 'Blood pressure'), onselect: () => goto('/blood-pressure?add') }
			]}>{tr('Dodaj', 'Add')}</ActionMenu
		>
	{/snippet}

	{#if !rows}
		<ErrorState
			title={tr('Nie udało się wczytać pomiarów', 'Measurements could not load')}
			description={tr(
				'Sprawdź połączenie i spróbuj ponownie',
				'Check your connection and try again'
			)}
			onretry={() => void invalidate('app:measurements')}
		/>
	{:else if !recent.length}
		<EmptyState
			title={tr('Brak pomiarów z ostatnich 30 dni', 'No measurements in the last 30 days')}
			description={tr(
				'Połącz zegarek lub telefon, a sen, tętno i kroki pojawią się tutaj',
				'Connect a watch or phone and sleep, heart rate and steps will show here'
			)}
		>
			{#snippet action()}
				<Button href="/settings/connections">{tr('Połącz urządzenie', 'Connect a device')}</Button>
			{/snippet}
		</EmptyState>
	{/if}
	{#each recent as { title, items } (title)}
		<Section {title}>
			<div class="tiles">
				{#each items as { metric, unit, latest, average, points } (metric)}
					{const shown = $derived(measure(latest.value, unit))}
					<MetricTile
						href={`/measurements?metric=${metric}`}
						label={metricName(metric)}
						figure={shown.figure}
						unit={shown.unit}
						when={relativeDay(latest.day, today)}
						note={average === null
							? undefined
							: `${tr('śr.', 'avg')} ${measureText(average, unit)}`}
						values={points.map(({ value }) => value).toReversed()}
					/>
				{/each}
			</div>
		</Section>
	{/each}
	{#if rows && silent.length}
		<div class="silent">
			<Disclosure
				summary={tr('Bez pomiarów z ostatnich 30 dni', 'Nothing in the last 30 days')}
				hint={String(silent.length)}
			>
				<ul role="list" class="flex flex-wrap gap-x-5 gap-y-2">
					{#each silent as { metric } (metric)}
						<li><Link href={`/measurements?metric=${metric}`}>{metricName(metric)}</Link></li>
					{/each}
				</ul>
			</Disclosure>
		</div>
	{/if}
</Page>

<style>
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 14rem), 1fr));
		gap: var(--sui-space-3);
	}
	.silent {
		margin-block-start: var(--sui-space-6);
	}
	@media (max-width: 47.9375rem) {
		.tiles {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	@media (max-width: 21.875rem) {
		.tiles {
			grid-template-columns: 1fr;
		}
	}
</style>

<script lang="ts">
	import { Button, EmptyState, ErrorState, Link, Section } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { formatDelta, relativeDay } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { measure, measureText, metricName } from '$lib/metrics';
	import MetricTile from '$lib/ui/MetricTile.svelte';
	import { delayed, reviewSeries, type Reading, type Series, type Sync } from './weekly/review';

	let {
		days,
		daily,
		health,
		clock
	}: {
		days: string[];
		daily: Reading[] | null;
		health: Sync[] | null;
		clock: { today: string; instant: number };
	} = $props();

	const order = [
		'sleep',
		'resting_heart_rate',
		'hrv',
		'body_battery',
		'steps',
		'weight',
		'session',
		'stress'
	];
	const series = $derived(
		reviewSeries(days, daily ?? [], [], [], {}, clock)
			.filter(({ points }) => points.some(({ value }) => value !== null))
			.sort((left, right) => order.indexOf(left.metric) - order.indexOf(right.metric))
	);
	const late = $derived([
		...new Set(
			(health ?? [])
				.filter(({ state }) => state !== 'unsupported')
				.filter((sync) => sync.state !== 'ok' || delayed(sync))
				.map(({ metric }) => metricName(metric))
		)
	]);

	function trend({ metric, unit, current, change }: Series) {
		if (current.value === null) return undefined;
		const text = `${tr('śr.', 'avg')} ${measureText(current.value, unit)}`;
		if (change.value === null || !change.count) return text;
		const rounded =
			metric === 'weight' ? Math.round(change.value * 10) / 10 : Math.round(change.value);
		if (!rounded) return `${text}, ${tr('bez zmian', 'no change')}`;
		const delta =
			unit === 'min' && Math.abs(rounded) >= 60
				? `${rounded > 0 ? '+' : '−'}${measureText(Math.abs(rounded), unit)}`
				: `${formatDelta(rounded)}${unit === 'min' ? ' min' : ''}`;
		return `${text}, ${delta}`;
	}
</script>

<Section
	title={tr('Ostatnie pomiary', 'Latest measurements')}
	description={series.length
		? tr(
				'Pod wartością średnia z 7 dni i zmiana wobec poprzedniego tygodnia',
				'Below each value, the 7-day average and the change from the week before'
			)
		: undefined}
>
	{#if daily === null}
		<ErrorState
			title={tr('Nie udało się wczytać pomiarów', 'Measurements could not load')}
			description={tr('Reszta strony działa normalnie', 'The rest of the page still works')}
			onretry={() => invalidateAll()}
		/>
	{:else if series.length}
		<div class="tiles">
			{#each series as item (item.metric + item.label)}
				{const last = $derived(item.points.findLast(({ value }) => value !== null))}
				{#if last}
					{const shown = $derived(measure(last.value, item.unit))}
					<MetricTile
						href={`/measurements?metric=${item.metric}`}
						label={metricName(item.metric, last.rows[0]?.definition)}
						figure={shown.figure}
						unit={shown.unit}
						when={relativeDay(last.day, clock.today)}
						note={trend(item)}
						values={item.points.map(({ value }) => value)}
					/>
				{/if}
			{/each}
		</div>
		{#if late.length}
			<p class="mt-3 text-sm text-secondary">
				{tr('Dane się spóźniają', 'Data is running late')} · {late.join(', ')}.
				<Link href="/settings/connections">{tr('Sprawdź połączenia', 'Check connections')}</Link>
			</p>
		{/if}
	{:else}
		<EmptyState
			title={tr('Brak pomiarów z ostatnich 14 dni', 'No measurements in the last 14 days')}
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
</Section>

<style>
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 14rem), 1fr));
		gap: var(--sui-space-3);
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

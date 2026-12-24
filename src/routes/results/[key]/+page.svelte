<script lang="ts">
	import { BackLink, Link, Pill, Section } from '@smykla-skalski/sui';
	import { formatDate, formatDelta, formatNumber } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { buildMarkers, change, flagName, rangeText, resultText } from '$lib/markers';
	import Page from '$lib/ui/Page.svelte';
	import RangeBar from '$lib/ui/RangeBar.svelte';
	import TrendChart from '$lib/ui/TrendChart.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const marker = $derived(buildMarkers(data.examinations).find(({ key }) => key === data.key)!);
	const latest = $derived(marker.latest);
	const result = $derived(latest.result);
	const range = $derived(rangeText(result));
	const delta = $derived(change(marker));
	const comparable = $derived(
		marker.history
			.filter((point) => point.result.value_numeric !== null && point.result.unit === result.unit)
			.toReversed()
	);
	const skipped = $derived(marker.history.length - comparable.length);
</script>

<Page
	title={marker.name}
	description={count(marker.history.length, ['pomiar', 'pomiary', 'pomiarów'], ['value', 'values'])}
>
	{#snippet kicker()}<BackLink
			href="/results"
			label={tr('Wszystkie wskaźniki', 'All markers')}
		/>{/snippet}

	<div class="latest">
		<div>
			<p class="text-sm text-secondary">
				{tr('Najnowszy wynik', 'Latest result')} · {formatDate(latest.date)}
			</p>
			<p class="figure">
				{resultText(result)}<span class="unit">&nbsp;{result.unit ?? ''}</span>
			</p>
			{#if delta}<p class="text-sm text-secondary">
					{formatDelta(delta)}
					{tr('od poprzedniego', 'from the previous one')}
				</p>{/if}
		</div>
		<div class="standing">
			<p class="flex flex-wrap items-center gap-2">
				{#if latest.flag}<Pill tone="danger">{flagName(latest.flag)}</Pill>
				{:else if range}<Pill tone="success">{tr('W normie', 'In range')}</Pill>{/if}
				<span class="text-sm text-secondary"
					>{range
						? `${tr('norma', 'range')} ${range} ${result.unit ?? ''}`
						: tr('laboratorium nie podało normy', 'the lab gave no range')}</span
				>
			</p>
			{#if result.value_numeric !== null && (result.reference_min !== null || result.reference_max !== null)}
				<RangeBar
					value={result.value_numeric}
					min={result.reference_min}
					max={result.reference_max}
					flagged={latest.flag !== null}
				/>
			{/if}
		</div>
	</div>

	{#if comparable.length > 1}
		<Section title={tr('Zmiany w czasie', 'Change over time')}>
			<TrendChart
				label={`${marker.name}, ${formatDate(comparable[0].date)} – ${formatDate(latest.date)}`}
				points={comparable.map((point) => ({
					date: point.date,
					value: point.result.value_numeric ?? 0,
					flagged: point.flag !== null
				}))}
				band={{ min: result.reference_min, max: result.reference_max }}
				format={(value) => formatNumber(value)}
			/>
			<p class="mt-2 text-sm text-secondary">
				{tr(
					'Pasmo to norma z najnowszego badania. Laboratoria mogą używać różnych norm.',
					'The band is the range from the newest exam. Labs can use different ranges.'
				)}
				{#if skipped}
					{tr(
						`Wykres pomija ${count(skipped, ['wynik', 'wyniki', 'wyników'], ['value', 'values'])} w innej jednostce lub zapisane słownie.`,
						`The chart leaves out ${count(skipped, ['wynik', 'wyniki', 'wyników'], ['value', 'values'])} in another unit or written in words.`
					)}
				{/if}
			</p>
		</Section>
	{/if}

	<Section title={tr('Wszystkie wartości', 'All values')}>
		<ul role="list" class="history">
			{#each marker.history as point (point.examinationId)}
				<li>
					<Link href={`/examinations/${point.examinationId}`}>{formatDate(point.date)}</Link>
					<span class="tabular-nums"
						><strong>{resultText(point.result)}</strong>
						<span class="text-sm text-secondary">{point.result.unit ?? ''}</span></span
					>
					<span class="text-sm text-secondary"
						>{rangeText(point.result)
							? `${tr('norma', 'range')} ${rangeText(point.result)}`
							: tr('bez normy', 'no range')}</span
					>
					<span
						>{#if point.flag}<Pill tone="danger">{flagName(point.flag)}</Pill>{/if}</span
					>
				</li>
			{/each}
		</ul>
	</Section>
</Page>

<style>
	.latest {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: var(--sui-space-5) var(--sui-space-8);
		margin-block-end: var(--sui-rhythm-section-gap);
	}
	.figure {
		font-size: 2.5rem;
		font-weight: 700;
		line-height: 3rem;
		letter-spacing: -0.02em;
		font-variant-numeric: tabular-nums;
	}
	.unit {
		color: var(--sui-text-secondary);
		font-size: 1.0625rem;
		font-weight: 500;
		letter-spacing: 0;
	}
	.standing {
		display: grid;
		gap: var(--sui-space-3);
		flex: 1 1 16rem;
		max-inline-size: 26rem;
	}
	.history li {
		display: grid;
		grid-template-columns: 9rem minmax(0, 1fr) minmax(0, 1fr) 9rem;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.history li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	@media (max-width: 47.9375rem) {
		.history li {
			grid-template-columns: 1fr auto;
		}
		.history li > :nth-child(even) {
			text-align: end;
		}
	}
</style>

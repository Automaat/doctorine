<script lang="ts">
	import { Link } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import type { Night } from '$lib/homeAssistant';
	import { measureText, metricName, sourceName } from '$lib/metrics';
	import { aligned, identity, localStamp, type Reading, type Series } from './review';

	let {
		day,
		index,
		series,
		night,
		choose
	}: {
		day: string;
		index: number;
		series: Series[];
		night: Night | undefined;
		choose: (day: string, id: string) => void;
	} = $props();

	const names = (items: Series[]) =>
		items.map(({ metric, definition }) => metricName(metric, definition)).join(', ');

	const found = $derived(series.filter(({ points }) => points[index].value !== null));
	const gaps = $derived(series.filter(({ points }) => points[index].value === null));
	const changes = $derived(series.filter(({ points }) => points[index].changed));
	const weight = $derived(series.find(({ metric }) => metric === 'weight')?.points[index]);
	const sleep = $derived(series.find(({ metric }) => metric === 'sleep')?.points[index]);

	const sources = $derived([
		...new Set(
			found.flatMap(({ points }) => points[index].rows.map((row) => sourceName(row.source_id)))
		)
	]);

	/** Daily values carry the time of a day boundary, so only timed readings show one. */
	function clock(row: Reading) {
		if (!row.observed_at || !['weight', 'sleep', 'session'].includes(row.metric)) return '';
		const start = localStamp(row, false);
		if (!row.ended_at) return start;
		return `${start}–${localStamp({ ...row, observed_at: row.ended_at }, false)}`;
	}

	function notes(row: Reading) {
		const quality: Record<string, string> = {
			estimated: tr('szacunek', 'estimate'),
			derived: tr('wyliczone', 'calculated')
		};
		const local = Intl.DateTimeFormat().resolvedOptions().timeZone;
		return [
			sources.length > 1 ? sourceName(row.source_id) : '',
			clock(row),
			row.timezone && row.timezone !== local
				? `${tr('czas', 'time in')} ${row.timezone.split('/').at(-1)?.replaceAll('_', ' ')}`
				: '',
			quality[row.quality],
			row.revision > 1 && row.source_id !== 'manual' ? tr('poprawione', 'corrected') : ''
		]
			.filter(Boolean)
			.join(' · ');
	}

	function weighIn(row: Reading, rows: Reading[]) {
		const label = (offset: boolean, of = row) =>
			[measureText(of.value, of.unit), sourceName(of.source_id), localStamp(of, offset)].join(
				' · '
			);
		const twin = rows.some((other) => other !== row && label(false, other) === label(false));
		return label(twin);
	}

	const air = $derived.by(() => {
		if (!night) return null;
		const values = [
			night.average_ppm === null
				? tr('brak średniej', 'no average')
				: `${tr('średnio', 'average')} ${measureText(night.average_ppm, 'ppm')}`,
			night.peak_ppm === null
				? tr('brak najwyższej wartości', 'no peak')
				: `${tr('najwyżej', 'peak')} ${measureText(night.peak_ppm, 'ppm')}`
		];
		const minutes = (seconds: number) => measureText(seconds / 60, 'min');
		return {
			values: `CO₂ ${values.join(', ')}`,
			notes: [
				`${tr('pokój', 'room')} ${night.room_id}`,
				`${night.start.slice(11, 16)}–${night.end.slice(11, 16)}`,
				night.fallback
					? tr('stałe godziny, bo brak pomiaru snu', 'fixed hours, as no sleep was measured')
					: aligned(sleep?.rows[0], night)
						? tr('w czasie snu', 'during sleep')
						: tr('nie pasuje do pokazanego snu', 'does not match the sleep shown'),
				`${tr('zmierzono', 'measured')} ${minutes(night.covered_seconds)} ${tr('z', 'of')} ${minutes(night.duration_seconds)}`
			].join(' · ')
		};
	});
</script>

<div class="detail">
	{#if changes.length}
		<p>
			<strong>{tr('Od tego dnia inne źródło', 'New source from this day')}</strong> · {names(
				changes
			)}
		</p>
	{/if}
	{#if weight && weight.options.length > 1}
		<label class="field-label">
			<span
				>{tr(
					'Które ważenie liczyć? Zmienia tylko ten widok',
					'Weigh-in to use, in this view only'
				)}</span
			>
			<select
				class="native-field"
				value={identity(weight.rows[0])}
				onchange={(event) => choose(day, event.currentTarget.value)}
			>
				{#each weight.options as row (identity(row))}
					<option value={identity(row)}>{weighIn(row, weight.options)}</option>
				{/each}
			</select>
		</label>
	{/if}
	{#if found.length || air}
		<dl>
			{#each found as item (item.label)}
				{#each item.points[index].rows as row, i (`${identity(row)}-${i}`)}
					{const note = $derived(notes(row))}
					{const byHand = $derived(row.source_id === 'manual')}
					<div>
						<dt>{metricName(item.metric, item.definition)}</dt>
						<dd>{measureText(row.value, row.unit)}</dd>
						{#if note || byHand}
							<dd class="quiet">
								{note}{note && byHand ? ' · ' : ''}{#if byHand}<Link href="/weights"
										>{tr('Zobacz pomiary', 'View entries')}</Link
									>{/if}
							</dd>
						{/if}
					</div>
				{/each}
			{/each}
			{#if air}
				<div>
					<dt>{tr('Powietrze w sypialni', 'Bedroom air')}</dt>
					<dd class="wide">{air.values}</dd>
					<dd class="quiet">{air.notes}</dd>
				</div>
			{/if}
		</dl>
	{/if}
	{#if gaps.length || sources.length === 1}
		<p class="quiet">
			{#if sources.length === 1}{tr('Źródło', 'Source')} · {sources[0]}<br />{/if}
			{#if gaps.length}{tr('Bez danych', 'No data')} · {names(gaps)}{/if}
		</p>
	{/if}
</div>

<style>
	.detail {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--sui-space-3);
		font-size: var(--sui-font-size-meta);
	}
	.field-label {
		max-inline-size: 26rem;
	}
	dl > div {
		display: grid;
		grid-template-columns: 11rem 7rem minmax(0, 1fr);
		gap: 0 var(--sui-space-4);
		padding-block: var(--sui-space-1);
	}
	dt {
		font-weight: 500;
	}
	.wide,
	.wide + .quiet {
		grid-column: 2 / -1;
	}
	.quiet {
		color: var(--sui-text-secondary);
	}
	@container days (max-width: 40rem) {
		dl > div {
			grid-template-columns: minmax(0, 1fr) auto;
		}
		dl > div > .wide,
		dl > div > .quiet {
			grid-column: 1 / -1;
		}
	}
</style>

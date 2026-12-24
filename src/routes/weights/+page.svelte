<script lang="ts">
	import {
		Button,
		ConfirmDialog,
		EmptyState,
		Field,
		IconButton,
		Section,
		SegmentedControl,
		Textarea,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '$lib/apiClient';
	import { formatDate, formatDelta, formatNumber, relativeDay } from '$lib/format';
	import { tr } from '$lib/i18n';
	import type { WeightEntry } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';
	import Page from '$lib/ui/Page.svelte';
	import TrendChart from '$lib/ui/TrendChart.svelte';
	import type { PageData } from './$types';
	import { weightSeries, within } from './series';

	const step = 20;

	let { data }: { data: PageData } = $props();
	let adding = $state(page.url.searchParams.has('add'));
	let removing = $state<WeightEntry | null>(null);
	let asking = $state(false);
	let period = $state<string | null>('12');
	let shown = $state(step);

	const entries = $derived(
		[...data.weights].sort((left, right) => right.measured_on.localeCompare(left.measured_on))
	);
	const all = $derived(weightSeries(data.weights, data.readings));
	const visible = $derived(within(all, data.today, period === 'all' ? null : Number(period)));
	const latest = $derived(all.at(-1));
	const earliest = $derived(visible[0]);

	const kilograms = (value: number) => `${formatNumber(value, { maximumFractionDigits: 1 })} kg`;

	/** A failed refresh must not read as a failed save, which would invite a second entry. */
	async function refresh(title: string) {
		toast({ title });
		await invalidateAll().catch(() =>
			toast({
				title: tr('Odśwież stronę, aby zobaczyć zmianę', 'Reload the page to see the change')
			})
		);
	}

	async function add(form: FormData) {
		const weight = Number(String(form.get('weight_kg')).replace(',', '.'));
		if (!Number.isFinite(weight) || weight <= 0 || weight >= 1000)
			throw new Error(tr('Podaj masę w kilogramach, np. 78,5', 'Enter kilograms, such as 78.5'));
		await api.post('/api/weights', {
			measured_on: form.get('measured_on'),
			weight_kg: weight,
			notes: String(form.get('notes') ?? '').trim() || null
		});
		await refresh(tr('Pomiar zapisany', 'Measurement saved'));
	}

	async function remove() {
		if (!removing) return;
		await api.del(`/api/weights/${removing.id}`);
		await refresh(tr('Pomiar usunięty', 'Measurement deleted'));
	}
</script>

{#snippet open()}
	<Button tone="signal" onclick={() => (adding = true)}
		>{tr('Dodaj pomiar', 'Add measurement')}</Button
	>
{/snippet}

<Page title={tr('Masa ciała', 'Weight')} actions={open}>
	{#if latest}
		<div class="summary">
			<div>
				<p class="text-sm text-secondary">
					{tr('Ostatni pomiar', 'Latest')} · {relativeDay(latest.date, data.today)}
				</p>
				<p class="figure">{kilograms(latest.value)}</p>
				{#if earliest && earliest !== latest}
					<p class="text-sm text-secondary">
						{formatDelta(latest.value - earliest.value, { maximumFractionDigits: 1 })} kg {tr(
							'od',
							'since'
						)}
						{formatDate(earliest.date)}
					</p>
				{/if}
			</div>
			<SegmentedControl
				label={tr('Okres', 'Period')}
				hideLabel
				bind:value={period}
				options={[
					{ value: '3', label: tr('3 mies.', '3 mo') },
					{ value: '12', label: tr('Rok', 'Year') },
					{ value: 'all', label: tr('Wszystko', 'All') }
				]}
			/>
		</div>
		{#if visible.length}
			<TrendChart
				points={visible}
				label={tr('Masa ciała w czasie', 'Weight over time')}
				format={kilograms}
			/>
		{:else}
			<p class="text-secondary">
				{tr('Brak pomiarów w tym okresie', 'No measurements in this period')}
			</p>
		{/if}
	{/if}

	<Section
		title={tr('Wpisane ręcznie', 'Added by hand')}
		count={entries.length || undefined}
		description={data.readings.length
			? tr(
					'Wykres łączy je z odczytami z wagi',
					'The chart joins these with readings from your scale'
				)
			: undefined}
	>
		{#if entries.length}
			<ul role="list" class="rows">
				{#each entries.slice(0, shown) as entry (entry.id)}
					<li>
						<span>{formatDate(entry.measured_on)}</span>
						<strong class="tabular-nums">{kilograms(entry.weight_kg)}</strong>
						<span class="note text-sm text-secondary">{entry.notes ?? ''}</span>
						<IconButton
							icon="trash"
							label={`${tr('Usuń pomiar z', 'Delete the measurement from')} ${formatDate(entry.measured_on)}`}
							onclick={() => {
								removing = entry;
								asking = true;
							}}
						/>
					</li>
				{/each}
			</ul>
			{#if entries.length > shown}
				<div class="mt-3">
					<Button onclick={() => (shown += step)}>{tr('Pokaż więcej', 'Show more')}</Button>
				</div>
			{/if}
		{:else}
			<EmptyState
				title={tr('Nie ma ręcznych pomiarów', 'No measurements by hand')}
				description={tr(
					'Dodaj masę ciała, aby zobaczyć zmiany w czasie',
					'Add your weight to see how it changes'
				)}
				action={open}
			/>
		{/if}
	</Section>
</Page>

<FormModal
	bind:open={adding}
	title={tr('Dodaj masę ciała', 'Add weight')}
	submitLabel={tr('Zapisz pomiar', 'Save measurement')}
	save={add}
>
	<Field
		label={tr('Masa (kg)', 'Weight (kg)')}
		name="weight_kg"
		inputmode="decimal"
		placeholder={latest ? formatNumber(latest.value, { maximumFractionDigits: 1 }) : '78,5'}
		autocomplete="off"
		required
	/>
	<label class="field-label"
		><span>{tr('Data', 'Date')}</span>
		<input
			class="native-field"
			type="date"
			name="measured_on"
			value={data.today}
			max={data.today}
			required
		/>
	</label>
	<label class="field-label"
		><span>{tr('Notatka (opcjonalnie)', 'Note (optional)')}</span>
		<Textarea name="notes" rows={2} />
	</label>
</FormModal>

<ConfirmDialog
	bind:open={asking}
	title={tr('Usunąć ten pomiar?', 'Delete this measurement?')}
	consequence={removing
		? `${formatDate(removing.measured_on)}, ${kilograms(removing.weight_kg)}. ${tr('Tego nie da się cofnąć', 'This cannot be undone')}`
		: ''}
	confirmLabel={tr('Usuń pomiar', 'Delete measurement')}
	tone="stop"
	onconfirm={remove}
/>

<style>
	.summary {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		justify-content: space-between;
		gap: var(--sui-space-4);
		margin-block-end: var(--sui-space-4);
	}
	.figure {
		font-size: 2.5rem;
		font-weight: 700;
		line-height: 3rem;
		letter-spacing: -0.02em;
		font-variant-numeric: tabular-nums;
	}
	.rows li {
		display: grid;
		grid-template-columns: 8rem 6rem minmax(0, 1fr) auto;
		align-items: center;
		gap: 0 var(--sui-space-4);
		min-block-size: 2.75rem;
	}
	.rows li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	@media (max-width: 47.9375rem) {
		.rows li {
			grid-template-columns: 1fr auto auto;
			padding-block: var(--sui-space-1);
		}
		.note:empty {
			display: none;
		}
		.note {
			order: 1;
			grid-column: 1 / -1;
		}
	}
</style>

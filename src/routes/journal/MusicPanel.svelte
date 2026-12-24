<script lang="ts">
	import {
		ActionMenu,
		Button,
		ConfirmDialog,
		Disclosure,
		ErrorState,
		FactList,
		Section,
		SegmentedControl,
		type ActionMenuItem
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { formatDate, formatNumber, formatRange } from '$lib/format';
	import { tr } from '$lib/i18n';
	import FormModal from '$lib/ui/FormModal.svelte';
	import { before, duration, week, type MusicRow, type MusicTotal } from './music';
	import type { Consent } from './journal';

	let { account, day, consents }: { account: number; day: string; consents: Consent[] } = $props();
	const path = '/api/sync/aggregates';
	const granted = $derived(
		consents.some((c) => c.source === 'device' && c.purpose === 'music' && c.granted)
	);
	let rows = $state<MusicRow[]>();
	let error = $state('');
	let editing = $state(false);
	let busy = $state(false);
	let generation = 0;
	let controller: AbortController;
	$effect(() => {
		void account;
		void day;
		controller = new AbortController();
		rows = undefined;
		editing = busy = false;
		error = '';
		return () => {
			controller.abort();
			generation++;
		};
	});
	let asking = $state(false);
	let length = $state<number>();
	let plays = $state<number>();
	let skips = $state<number>();
	let coverage = $state<string | null>('partial');
	const selected = $derived(rows?.find((row) => row.day === day));
	const row = $derived(selected && 'values' in selected ? selected : undefined);
	const recent = $derived(week(rows ?? [], before(day, 6), day));
	const prior = $derived(week(rows ?? [], before(day, 13), before(day, 7)));
	const delta = $derived(
		recent.seconds !== undefined && prior.seconds !== undefined
			? recent.seconds - prior.seconds
			: undefined
	);

	const count = (value?: number) => (value === undefined ? null : formatNumber(value));
	const figures = (period: typeof recent) =>
		period.seconds === undefined
			? tr('brak danych', 'no data')
			: `${duration(period.seconds)} · ${tr('dni ze słuchaniem', 'listening days')} ${period.active}/${period.measured}${
					period.partial
						? ` · ${tr('zapisane częściowo', 'partly recorded')} ${period.partial}`
						: ''
				}`;
	const items = $derived<ActionMenuItem[]>([
		...(granted
			? [{ label: tr('Popraw', 'Correct'), icon: 'editor' as const, onselect: edit }]
			: []),
		{
			label: tr('Wycofaj', 'Withdraw'),
			icon: 'trash',
			tone: 'stop',
			onselect: () => (asking = true)
		}
	]);

	async function load() {
		const request = ++generation;
		busy = true;
		editing = false;
		error = '';
		rows = undefined;
		try {
			const totals = await api.get<MusicRow[]>(path, {
				signal: controller.signal,
				query: { family: 'music', from: before(day, 13), to: day }
			});
			if (generation === request) rows = totals;
		} catch {
			if (generation !== request) return;
			error = tr('Nie udało się wczytać czasu słuchania', 'Listening totals could not load');
		} finally {
			if (generation === request) busy = false;
		}
	}

	const inMinutes = (total?: number) =>
		total === undefined ? undefined : Math.round(total / 0.6) / 100;

	/** Keeps the exact seconds unless the reader typed another number of minutes. */
	function seconds() {
		const saved = row?.values.listening_seconds;
		if (length == null) return undefined;
		return length === inMinutes(saved) ? saved : Math.round(length * 60);
	}

	function edit() {
		if (!row) return;
		length = inMinutes(row.values.listening_seconds);
		plays = row.values.plays;
		skips = row.values.skips;
		coverage = row.coverage;
		editing = true;
	}

	async function change(withdraw: boolean) {
		if (!row || busy || (!withdraw && !granted)) return;
		const request = ++generation;
		const identity = { family: 'music', day, revision: row.revision + 1 };
		const aggregate = withdraw
			? { ...identity, withdrawn: true }
			: {
					...identity,
					offset_minutes: row.offset_minutes,
					coverage: coverage as MusicTotal['coverage'],
					values: {
						listening_seconds: seconds(),
						plays: plays ?? undefined,
						skips: skips ?? undefined
					}
				};
		busy = true;
		error = '';
		try {
			const saved = await api.post<MusicRow>(path, { account_id: account, aggregate });
			if (generation !== request) return;
			rows = rows?.map((r) => (r.day === day ? saved : r));
			editing = false;
		} catch {
			if (generation !== request) return;
			rows = undefined;
			editing = false;
			error = tr(
				'Nie wiadomo, czy zmiana się zapisała. Wczytaj dane i sprawdź ten dzień',
				'The change is not confirmed. Load the day again and check it'
			);
		} finally {
			if (generation === request) busy = false;
		}
	}
</script>

{#snippet options()}
	<ActionMenu
		icon="more"
		align="end"
		label={tr('Opcje czasu słuchania', 'Listening options')}
		disabled={busy}
		{items}
	/>
{/snippet}

<Section
	title="Apple Music"
	description={granted
		? undefined
		: tr('Zgoda jest wyłączona, historia zostaje', 'The consent is off, saved history stays')}
	actions={row ? options : undefined}
>
	{#if error}
		<ErrorState
			title={error}
			description={tr('Spróbuj wczytać dane jeszcze raz', 'Try loading the data again')}
			onretry={load}
			{busy}
		/>
	{:else if !rows}
		<Button loading={busy} onclick={load}
			>{tr('Pokaż czas słuchania', 'Show listening time')}</Button
		>
	{:else if row}
		<FactList
			missingLabel={tr('brak danych', 'no data')}
			facts={[
				{ label: tr('Słuchanie', 'Listening'), value: duration(row.values.listening_seconds) },
				{ label: tr('Odtworzenia', 'Plays'), value: count(row.values.plays) },
				{ label: tr('Pominięcia', 'Skips'), value: count(row.values.skips) }
			]}
		/>
		{#if row.coverage === 'partial'}
			<p class="mt-3 text-sm text-secondary">
				{tr('Zapisano tylko część dnia', 'Only part of the day was recorded')}
			</p>
		{/if}
	{:else}
		<p class="text-secondary">
			{selected
				? tr('Dane z tego dnia są wycofane', 'Totals for this day are withdrawn')
				: tr('Brak danych z tego dnia', 'No listening totals for this day')}
		</p>
	{/if}
	{#if rows}
		<div class="mt-3">
			<Disclosure
				summary={tr('Tydzień do tygodnia', 'Week by week')}
				hint={delta === undefined
					? undefined
					: `${delta > 0 ? '+' : delta < 0 ? '−' : ''}${duration(Math.abs(delta))}`}
			>
				<div class="grid max-w-prose gap-4">
					<FactList
						layout="rows"
						facts={[recent, prior].map((period) => ({
							label: formatRange(period.from, period.to),
							value: figures(period)
						}))}
					/>
					<p class="text-sm text-secondary">
						{tr(
							'Sumy dzienne pochodzą z połączonego urządzenia. Brakujący czas zostaje nieznany, a oba tygodnie mogą mieć inną liczbę pełnych dni.',
							'Daily totals come from a paired device. Missing time stays unknown, and the two weeks can hold a different number of full days.'
						)}
					</p>
				</div>
			</Disclosure>
		</div>
	{/if}
</Section>

<FormModal
	bind:open={editing}
	title={tr('Popraw czas słuchania', 'Correct listening time')}
	description={`${formatDate(day)}. ${tr('Po poprawce ten dzień zmienisz już tylko w Doctorine', 'After a correction, only you can change this day, in Doctorine')}`}
	submitLabel={tr('Zapisz poprawkę', 'Save correction')}
	save={async () => {
		if (length == null && plays == null && skips == null)
			throw new Error(tr('Podaj choć jedną wartość', 'Enter at least one value'));
		await change(false);
	}}
>
	<label class="field-label"
		><span>{tr('Słuchanie w minutach', 'Listening in minutes')}</span>
		<input class="native-field" type="number" min="0" max="1500" step="any" bind:value={length} />
	</label>
	<label class="field-label"
		><span>{tr('Odtworzenia', 'Plays')}</span>
		<input class="native-field" type="number" min="0" max="10000" bind:value={plays} />
	</label>
	<label class="field-label"
		><span>{tr('Pominięcia', 'Skips')}</span>
		<input class="native-field" type="number" min="0" max="10000" bind:value={skips} />
	</label>
	<SegmentedControl
		label={tr('Zapis dnia', 'Day recorded')}
		bind:value={coverage}
		options={[
			{ value: 'partial', label: tr('Częściowy', 'Partly') },
			{ value: 'complete', label: tr('Pełny', 'Fully') }
		]}
	/>
	<p class="text-sm text-secondary">
		{tr('Puste pole oznacza brak danych', 'An empty field means no data')}
	</p>
</FormModal>

<ConfirmDialog
	bind:open={asking}
	title={tr('Wycofać dane z tego dnia?', 'Withdraw the totals for this day?')}
	consequence={`${formatDate(day)}. ${tr('Tego nie da się cofnąć, a urządzenie nie prześle ich ponownie', 'This cannot be undone and no device can send them again')}`}
	confirmLabel={tr('Wycofaj dane', 'Withdraw totals')}
	tone="stop"
	onconfirm={() => change(true)}
/>

<script lang="ts">
	import {
		ActionMenu,
		Button,
		ConfirmDialog,
		Disclosure,
		EmptyState,
		Field,
		Icon,
		Pill,
		Popover,
		Section,
		TextInput,
		toast
	} from '@smykla-skalski/sui';
	import { afterNavigate, invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { getLocalTimeZone, parseDate } from '@internationalized/date';
	import { api, ApiError } from '$lib/apiClient';
	import { formatNumber, formatRange, relativeDay } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { unitName } from '$lib/metrics';
	import {
		localTime,
		pairText,
		pressureInput,
		pressureSource,
		readingTime,
		type PressureReading,
		type PressureSummary
	} from '$lib/pressure';
	import FormModal from '$lib/ui/FormModal.svelte';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import PressureChart from './PressureChart.svelte';

	const path = '/api/blood-pressure';
	const step = 20;
	const uid = $props.id();

	let { data }: { data: PageData } = $props();
	let writing = $state(page.url.searchParams.has('add'));
	let editing = $state<PressureReading>();
	let removing = $state<PressureReading>();
	let asking = $state(false);
	let picking = $state(false);
	let trigger = $state<HTMLButtonElement | HTMLAnchorElement | null>(null);
	let periodForm = $state<HTMLFormElement>();
	let periodError = $state('');
	let shown = $state(step);

	const readings = $derived(data.history.readings);
	const summary = $derived(data.history.summary);
	const latest = $derived(readings.find((row) => !row.device_average) ?? readings[0]);
	const counted = $derived(readings.filter((row) => row.included && !row.device_average));
	const imported = $derived([
		...new Map(
			readings
				.filter((row) => row.source_id !== 'manual')
				.map((row) => [`${row.source_id}/${row.profile}`, row])
		).values()
	]);

	const readingCount = (n: number) =>
		count(n, ['pomiar', 'pomiary', 'pomiarów'], ['reading', 'readings']);
	const coverage = ({ count: n, days, period_days }: PressureSummary) =>
		tr(
			`${readingCount(n)}, ${days} z ${period_days} dni`,
			`${readingCount(n)}, ${days} of ${period_days} days`
		);

	afterNavigate(() => {
		if (periodForm?.contains(document.activeElement)) trigger?.focus();
		picking = false;
	});

	function write(row?: PressureReading) {
		editing = row;
		writing = true;
	}

	/** Runs after a change is stored, so a failed refresh never reads as a failed save. */
	async function refresh(title: string) {
		try {
			await invalidateAll();
			toast({ title });
		} catch {
			toast({
				title,
				description: tr('Odśwież stronę, aby zobaczyć zmianę', 'Reload to see the updated history')
			});
		}
	}

	async function save(form: FormData) {
		let input;
		try {
			input = pressureInput(form, editing);
		} catch {
			throw new Error(
				tr(
					'Ta godzina nie istnieje albo wypada dwa razy przy zmianie czasu. Wybierz inną.',
					'Choose a valid, unambiguous local time'
				)
			);
		}
		try {
			await (editing ? api.patch(`${path}/${editing.group_id}`, input) : api.post(path, input));
		} catch (error) {
			if (error instanceof ApiError) throw error;
			throw new Error(tr('Nie udało się zapisać. Spróbuj ponownie', 'Could not save. Try again'), {
				cause: error
			});
		}
		const day = String(form.get('time')).slice(0, 10);
		await refresh(
			day < data.from || day > data.to
				? tr('Pomiar zapisany poza wybranym okresem', 'Reading saved outside the selected dates')
				: tr('Pomiar zapisany', 'Reading saved')
		);
	}

	async function remove() {
		if (!removing) return;
		await api.del(`${path}/${removing.group_id}`);
		await refresh(tr('Pomiar usunięty', 'Reading deleted'));
	}

	function checkPeriod(event: SubmitEvent) {
		const form = new FormData(event.currentTarget as HTMLFormElement);
		const from = parseDate(String(form.get('from')));
		const to = parseDate(String(form.get('to')));
		periodError = '';
		if (to.compare(from) < 0 || to.compare(from.add({ days: 30 })) > 0) {
			periodError = tr('Wybierz okres od 1 do 31 dni', 'Choose a range of 1 to 31 days');
			event.preventDefault();
		}
	}
</script>

{#snippet add()}
	<Button tone="signal" onclick={() => write()}>{tr('Dodaj pomiar', 'Add reading')}</Button>
{/snippet}

<Page title={tr('Ciśnienie', 'Blood pressure')} actions={add}>
	<div class="summary">
		{#if latest}
			<div>
				<p class="text-sm text-secondary">
					{tr('Ostatni pomiar', 'Latest')} · {relativeDay(latest.day, data.today)}
				</p>
				<p class="figure">
					{pairText(latest.systolic, latest.diastolic)}<span class="unit">&nbsp;mmHg</span>
				</p>
				{#if summary.count}
					<p class="text-sm text-secondary">
						{tr('Średnio', 'Average')}
						{pairText(summary.mean_systolic, summary.mean_diastolic)}, {coverage(summary)}
					</p>
				{/if}
			</div>
		{:else}<div></div>{/if}
		<Button
			bind:element={trigger}
			popovertarget={`${uid}-period`}
			aria-expanded={picking}
			aria-label={`${tr('Wybierz okres, teraz', 'Choose dates, now')} ${formatRange(data.from, data.to)}`}
		>
			{formatRange(data.from, data.to)}
			{#snippet trailing()}<Icon name="chevron-down" />{/snippet}
		</Button>
	</div>
	<Popover
		bind:open={picking}
		anchor={trigger}
		id={`${uid}-period`}
		align="end"
		role="dialog"
		aria-label={tr('Wybierz okres', 'Choose dates')}
	>
		<form
			bind:this={periodForm}
			class="period"
			method="GET"
			onsubmit={checkPeriod}
			data-sveltekit-keepfocus
		>
			<label class="field-label"
				><span>{tr('Od', 'From')}</span><input
					class="native-field"
					type="date"
					name="from"
					value={data.from}
					required
				/></label
			>
			<label class="field-label"
				><span>{tr('Do', 'To')}</span><input
					class="native-field"
					type="date"
					name="to"
					value={data.to}
					required
				/></label
			>
			{#if periodError}<p class="text-sm text-danger" role="alert">{periodError}</p>{/if}
			<div class="flex justify-end">
				<Button type="submit" tone="signal">{tr('Pokaż', 'Show dates')}</Button>
			</div>
		</form>
	</Popover>

	{#if !readings.length}
		<EmptyState
			title={tr('Brak pomiarów w tym okresie', 'No readings in this period')}
			description={tr(
				'Dodaj wynik z ciśnieniomierza, a pojawi się tu wykres i średnia',
				'Add a reading from your monitor to see a chart and an average'
			)}
			action={add}
		/>
	{:else}
		{#if counted.length}
			<PressureChart
				readings={counted}
				from={data.from}
				to={data.to}
				label={`${tr('Ciśnienie', 'Blood pressure')}, ${formatRange(data.from, data.to)}`}
			/>
			<p class="mt-2 text-sm text-secondary">
				{tr(
					'Górny punkt to ciśnienie skurczowe, dolny rozkurczowe',
					'The upper point is systolic, the lower one diastolic'
				)}
			</p>
		{/if}

		<Section title={tr('Pomiary', 'Readings')} count={readings.length}>
			<ul role="list" class="rows">
				{#each readings.slice(0, shown) as row (row.source_id + row.profile + row.group_id)}
					<li>
						<span class="when"
							>{readingTime(row)}
							{#if row.timezone !== getLocalTimeZone()}<span class="text-sm text-secondary"
									>{row.timezone}</span
								>{/if}</span
						>
						<strong>{pairText(row.systolic, row.diastolic)}</strong>
						<span class="pulse text-secondary"
							>{row.pulse === null ? '' : `${formatNumber(row.pulse)} ${unitName('bpm')}`}</span
						>
						<span class="about text-sm text-secondary">
							{#if row.device_average}
								<Pill>{tr('średnia z urządzenia', 'device average')}</Pill>
							{:else if !row.included}
								<Pill>{tr('poza średnią', 'not in the average')}</Pill>
							{/if}
							<span
								>{[row.source_id === 'manual' ? '' : pressureSource(row), row.session_id]
									.filter(Boolean)
									.join(', ')}</span
							>
						</span>
						<span class="act">
							{#if row.source_id === 'manual'}
								<ActionMenu
									icon="more"
									align="end"
									label={`${tr('Opcje pomiaru z', 'Options for the reading from')} ${readingTime(row)}`}
									items={[
										{ label: tr('Popraw', 'Edit'), icon: 'editor', onselect: () => write(row) },
										{
											label: tr('Usuń', 'Delete'),
											icon: 'trash',
											tone: 'stop',
											onselect: () => {
												removing = row;
												asking = true;
											}
										}
									]}
								/>
							{/if}
						</span>
					</li>
				{/each}
			</ul>
			{#if readings.length > shown}
				<div class="mt-3">
					<Button onclick={() => (shown += step)}>{tr('Pokaż więcej', 'Show more')}</Button>
				</div>
			{/if}
		</Section>

		{#if data.history.sessions.length}
			<Section
				title={tr('Średnie z serii', 'Session averages')}
				description={tr(
					'Seria to pomiary o tej samej nazwie, np. „przed wizytą”',
					'A session is a set of readings with the same name, such as “before the visit”'
				)}
			>
				<ul role="list" class="rows sessions">
					{#each data.history.sessions as session (session.source_id + session.profile + session.session_id)}
						<li>
							<span>{session.session_id}</span>
							<strong>{pairText(session.mean_systolic, session.mean_diastolic)}</strong>
							<span class="text-sm text-secondary"
								>{readingCount(session.count)}, {count(
									session.days,
									['dzień', 'dni', 'dni'],
									['day', 'days']
								)}{session.source_id === 'manual' ? '' : `, ${pressureSource(session)}`}</span
							>
						</li>
					{/each}
				</ul>
			</Section>
		{/if}

		<div class="more">
			<Disclosure summary={tr('Jak to liczymy', 'How this is counted')}>
				<ul class="notes">
					<li>
						{tr(
							'Średnia bierze każdy pojedynczy pomiar raz. Jeśli jednego dnia są dwa źródła, liczy się ważniejsze.',
							'The average takes each single reading once. When a day has two sources, the higher-priority one counts.'
						)}
					</li>
					<li>
						{tr(
							'Pomiary wpisane ręcznie mają pierwszeństwo przed urządzeniami.',
							'Readings added by hand take priority over devices.'
						)}
					</li>
					<li>
						{tr(
							'Średnie policzone przez urządzenie widać tylko na liście.',
							'Averages made by a device show only in the list.'
						)}
					</li>
					<li>
						{tr(
							'Seria liczy wszystkie swoje pojedyncze pomiary z wybranego okresu, osobno dla każdego urządzenia.',
							'A session uses all its single readings within the selected dates, separately for each device.'
						)}
					</li>
				</ul>
			</Disclosure>
			{#if imported.length}
				<Disclosure summary={tr('Urządzenia', 'Devices')}>
					<ul class="notes">
						{#each imported as row (row.source_id + row.profile)}
							<li>
								{pressureSource(row)}{#if row.profile}, {tr('identyfikator', 'identifier')}
									<span class="break-all">{row.profile}</span>{/if}
							</li>
						{/each}
					</ul>
				</Disclosure>
			{/if}
		</div>
	{/if}
</Page>

<FormModal
	bind:open={writing}
	title={editing
		? tr('Popraw pomiar', 'Edit reading')
		: tr('Dodaj ciśnienie', 'Add blood pressure')}
	description={tr(
		'Ciśnienie w mmHg, tętno w uderzeniach na minutę',
		'Pressure in mmHg, pulse in beats per minute'
	)}
	submitLabel={editing ? tr('Zapisz zmiany', 'Save changes') : tr('Zapisz pomiar', 'Save reading')}
	{save}
>
	<div class="grid grid-cols-2 gap-4">
		<Field
			label={tr('Skurczowe (górne)', 'Systolic (upper)')}
			type="number"
			inputmode="decimal"
			step="any"
			min="0.01"
			max="999.99"
			name="systolic"
			value={editing?.systolic}
			required
		/>
		<Field
			label={tr('Rozkurczowe (dolne)', 'Diastolic (lower)')}
			type="number"
			inputmode="decimal"
			step="any"
			min="0.01"
			max="999.99"
			name="diastolic"
			value={editing?.diastolic}
			required
		/>
	</div>
	<Field
		label={tr('Tętno (opcjonalnie)', 'Pulse (optional)')}
		type="number"
		inputmode="decimal"
		step="any"
		min="0.01"
		max="999.99"
		name="pulse"
		value={editing?.pulse ?? undefined}
	/>
	<label class="field-label"
		><span
			>{tr(
				'Data i godzina',
				'Date and time'
			)}{#if editing && editing.timezone !== getLocalTimeZone()}
				({editing.timezone}){/if}</span
		>
		<input
			class="native-field"
			type="datetime-local"
			step={editing ? 1 : 60}
			name="time"
			value={editing ? localTime(editing) : localTime().slice(0, 16)}
			required
		/>
	</label>
	<Disclosure
		summary={tr('Nazwa serii', 'Session name')}
		hint={tr('opcjonalnie', 'optional')}
		open={!!editing?.session_id}
	>
		<div class="grid gap-2">
			<TextInput
				type="text"
				name="session"
				maxlength={64}
				value={editing?.session_id ?? ''}
				aria-label={tr('Nazwa serii', 'Session name')}
			/>
			<p class="text-sm text-secondary">
				{tr(
					'Nadaj tę samą nazwę pomiarom, które mają mieć wspólną średnią, także po północy. Każda nowa seria potrzebuje nowej nazwy.',
					'Use the same name for readings that share an average, also after midnight. Use a new name for each session.'
				)}
			</p>
		</div>
	</Disclosure>
</FormModal>

<ConfirmDialog
	bind:open={asking}
	title={tr('Usunąć ten pomiar?', 'Delete this reading?')}
	consequence={removing
		? `${readingTime(removing)}, ${pairText(removing.systolic, removing.diastolic)} mmHg. ${tr('Tego nie da się cofnąć', 'This cannot be undone')}`
		: ''}
	confirmLabel={tr('Usuń pomiar', 'Delete reading')}
	failedLabel={(reason) =>
		reason instanceof ApiError
			? reason.message
			: tr('Nie udało się usunąć. Spróbuj ponownie', 'Could not delete. Try again')}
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
	.unit {
		color: var(--sui-text-secondary);
		font-size: 1.0625rem;
		font-weight: 500;
		letter-spacing: 0;
	}
	.period {
		display: grid;
		gap: var(--sui-space-3);
		inline-size: min(18rem, 100%);
		padding: var(--sui-space-4);
	}
	.rows {
		container: rows / inline-size;
	}
	.rows li {
		display: grid;
		grid-template-columns: 11rem 6rem 6rem minmax(0, 1fr) 2.75rem;
		align-items: center;
		gap: 0 var(--sui-space-4);
		min-block-size: 2.75rem;
		font-variant-numeric: tabular-nums;
	}
	.rows li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.rows.sessions li {
		grid-template-columns: 11rem 6rem minmax(0, 1fr);
	}
	.when > span {
		display: block;
	}
	.about {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-2);
	}
	.act {
		justify-self: end;
	}
	.more {
		margin-block-start: var(--sui-space-6);
	}
	.notes {
		display: grid;
		gap: var(--sui-space-2);
		max-inline-size: 65ch;
		padding-inline-start: 1.125rem;
		list-style: disc;
	}
	@container rows (max-width: 40rem) {
		.rows li {
			grid-template: 'value when act' 'pulse about act' / 5.75rem minmax(0, 1fr) auto;
			row-gap: var(--sui-space-1);
			padding-block: var(--sui-space-2);
		}
		.rows li > strong {
			grid-area: value;
			font-size: 1.0625rem;
		}
		.when {
			grid-area: when;
		}
		.pulse {
			grid-area: pulse;
			font-size: var(--sui-font-size-control);
		}
		.about {
			grid-area: about;
		}
		.act {
			grid-area: act;
		}
		.rows.sessions li {
			grid-template: 'when value' 'about about' / minmax(0, 1fr) auto;
		}
	}
</style>

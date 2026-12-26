<script lang="ts">
	import { onMount } from 'svelte';
	import {
		ActionMenu,
		Button,
		ConfirmDialog,
		Disclosure,
		ErrorState,
		FactList,
		IconButton,
		Section,
		Skeleton,
		toast,
		type ActionMenuItem
	} from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { formatDate, formatRange } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { measureText, sourceName } from '$lib/metrics';
	import Page from '$lib/ui/Page.svelte';
	import { contexts, localTime } from '../journal';
	import DayRow from './DayRow.svelte';
	import WithinDay from './WithinDay.svelte';
	import PeriodEditor from './PeriodEditor.svelte';
	import {
		clockStatus,
		clockText,
		coverage,
		readingName,
		shiftDay,
		type Period,
		type Report
	} from './timeline';

	let {
		account,
		initial = '',
		adding = false
	}: { account: number; initial?: string; adding?: boolean } = $props();
	let from = $state('');
	let today = $state('');
	let report = $state<Report>();
	const active = $derived(report?.journal_enabled === true);
	let draft = $state<Period>();
	let removing = $state<Period>();
	let asking = $state(false);
	let busy = $state(true);
	let failed = $state(false);
	let latest = 0;
	let suspended = false;
	function suspend() {
		suspended = true;
		latest++;
		report = undefined;
	}
	function resume() {
		if (!suspended || document.hidden) return;
		suspended = false;
		void load(from);
	}
	const current = $derived(shiftDay(today, -6));
	const until = $derived(shiftDay(from, 6) || '9999-12-31');

	onMount(async () => {
		today = localTime(new Date()).slice(0, 10);
		await load(shiftDay(initial, 0) || shiftDay(today, -6));
		if (adding && active && report) start();
	});
	/** Reads a week. Only the newest request may change the page, so quick steps never mix weeks. */
	async function load(day: string) {
		if (!day || suspended) return;
		const request = ++latest;
		busy = true;
		failed = false;
		report = undefined;
		from = day;
		try {
			const week = await api.get<Report>('/api/journal/timeline', {
				query: { from, to: until }
			});
			if (request !== latest) return;
			if (week.account_id !== account) {
				failed = true;
				return;
			}
			report = week;
		} catch {
			if (request === latest) failed = true;
		} finally {
			if (request === latest) busy = false;
		}
	}
	function afterReturn(period: Period) {
		return period.confirmed && period.ended_at ? shiftDay(period.ended_at.slice(0, 10), 1) : '';
	}
	function start(period?: Period) {
		const day = report?.days.some((d) => d.day === today) ? today : from;
		draft = period ?? {
			source: 'doctorine',
			kind: 'context',
			context: 'workday',
			revision: 0,
			client_id: crypto.randomUUID(),
			observed_at: localTime(new Date(day + 'T12:00:00'))
		};
	}
	function explain(reason: unknown) {
		const status = reason instanceof ApiError ? reason.status : 0;
		if (status === 400)
			return tr(
				'Sprawdź daty. Koniec musi być po początku',
				'Check the dates. The end must follow the start'
			);
		if (status === 403)
			return tr(
				'Dziennik jest wyłączony, więc nic się nie zapisało',
				'The journal is off, so nothing was saved'
			);
		if (status === 409)
			return tr(
				'Ten okres się zmienił. Odśwież stronę i popraw go ponownie',
				'This period changed. Reload the page and correct it again'
			);
		return tr(
			'Nie wiadomo, czy zmiana się zapisała. Odśwież stronę i sprawdź',
			'The change is not confirmed. Reload the page and check'
		);
	}
	async function send(period: Period, withdraw = false) {
		const revision = period.revision + 1;
		const entry = withdraw
			? { source: period.source, client_id: period.client_id, withdrawn: true, revision }
			: { ...period, day: undefined, revision };
		await api.post('/api/journal', { account_id: account, entry });
		toast({
			title: withdraw
				? tr('Okres wycofany', 'Period withdrawn')
				: tr('Okres zapisany', 'Period saved')
		});
		void load(withdraw ? from : period.observed_at.slice(0, 10));
	}
	async function save(period: Period) {
		try {
			await send(period);
		} catch (reason) {
			throw new Error(explain(reason), { cause: reason });
		}
	}
	function span(period: Period) {
		const begins = period.observed_at.slice(0, 10);
		const ends = period.ended_at?.slice(0, 10);
		if (!ends)
			return period.confirmed
				? tr(
						`od ${formatDate(begins)}, bez daty powrotu`,
						`from ${formatDate(begins)}, no return date`
					)
				: formatDate(begins);
		return begins === ends ? formatDate(begins) : formatRange(begins, ends);
	}
	function options(period: Period): ActionMenuItem[] {
		const next = afterReturn(period);
		return [
			{
				label: tr('Popraw', 'Correct'),
				icon: 'editor',
				disabled: !active,
				description: active
					? undefined
					: tr('Najpierw włącz dziennik', 'Turn the journal on first'),
				onselect: () => start(period)
			},
			...(next
				? [
						{
							label: tr('Tydzień po powrocie', 'Week after return'),
							icon: 'calendar' as const,
							onselect: () => void load(next)
						}
					]
				: []),
			{ separator: true },
			{
				label: tr('Wycofaj', 'Withdraw'),
				icon: 'trash',
				tone: 'stop',
				onselect: () => {
					removing = period;
					asking = true;
				}
			}
		];
	}
</script>

<svelte:document onvisibilitychange={() => (document.hidden ? suspend() : resume())} />
<svelte:window onpagehide={suspend} onpageshow={resume} />

{#snippet add()}
	<Button tone="signal" onclick={() => start()}>{tr('Dodaj okres', 'Add period')}</Button>
{/snippet}

<Page title={tr('Podróże i dni', 'Travel and days')} actions={active && report ? add : undefined}>
	<Section title={from ? formatRange(from, until) : tr('Tydzień', 'Week')}>
		<div class="weeks">
			<IconButton
				toolbar
				icon="chevron-left"
				label={tr('Poprzedni tydzień', 'Previous week')}
				disabled={!shiftDay(from, -7)}
				onclick={() => load(shiftDay(from, -7))}
			/>
			<input
				class="native-field"
				type="date"
				aria-label={tr('Tydzień od dnia', 'Week starting')}
				min="0001-01-01"
				max="9999-12-31"
				required
				value={from}
				disabled={busy}
				onkeydown={(e) => {
					if (e.key === 'Enter') e.currentTarget.blur();
				}}
				onblur={(e) => {
					if (e.currentTarget.validity.valid && e.currentTarget.value !== from)
						void load(e.currentTarget.value);
					else e.currentTarget.value = from;
				}}
			/>
			<IconButton
				toolbar
				icon="chevron-right"
				label={tr('Następny tydzień', 'Next week')}
				disabled={!shiftDay(from, 7)}
				onclick={() => load(shiftDay(from, 7))}
			/>
			{#if from && from !== current}
				<Button onclick={() => load(current)}>{tr('Ostatnie 7 dni', 'Last 7 days')}</Button>
			{/if}
		</div>
		{#if report}
			{const snapshot = $derived(report)}
			{#if report.journal_enabled && report.telegram_reporting && report.telegram_history === 'new'}
				<p class="text-sm text-secondary">
					{tr(
						'Na osi czasu i w liczbie dni z danymi uwzględniamy tylko oceny z Telegrama zapisane od ostatniego wyrażenia zgody na raportowanie.',
						'The timeline and days with data include only Telegram ratings recorded since you last enabled reporting.'
					)}
				</p>
			{/if}
			<ol role="list">
				{#each report.days as day (day.day)}<DayRow {day} />{/each}
			</ol>
			<div class="mt-3">
				<Disclosure summary={tr('Oceny w ciągu dnia', 'Within-day ratings')}>
					<WithinDay report={snapshot} />
				</Disclosure>
				<Disclosure summary={tr('Ile dni ma dane', 'Days with data')}>
					<FactList
						facts={coverage(report.days, report.journal_enabled).map(({ label, days }) => ({
							label,
							value: `${days}/${report?.days.length}`
						}))}
					/>
				</Disclosure>
				<Disclosure summary={tr('Źródła i strefy czasowe', 'Sources and time zones')}>
					<ul role="list" class="evidence">
						{#each report.days as day (day.day)}
							<li>
								<h4>{formatDate(day.day, 'weekday')}</h4>
								<p>
									{clockStatus(day.clock_status)} ·
									{count(
										day.clocks?.length ?? 0,
										['przedział', 'przedziały', 'przedziałów'],
										['interval', 'intervals']
									)}
								</p>
								{#each day.clocks ?? [] as c, index (index)}
									<p>
										{c.kind === 'sleep' ? tr('Sen', 'Sleep') : tr('Trening', 'Training')} · {sourceName(
											c.source_id
										)}<br />
										{clockText(c.started_at, c.start_offset_minutes, c.start_provenance)} – {clockText(
											c.ended_at,
											c.end_offset_minutes,
											c.end_provenance
										)}
									</p>
								{/each}
								{#each day.readings ?? [] as r, index (index)}
									<p>
										{readingName(r)}
										{measureText(r.value, r.unit)} · {sourceName(
											r.source_id
										)}{#if r.original_day !== day.day},
											{tr('w źródle', 'in the source')}
											{formatDate(r.original_day, 'day')}{/if}
									</p>
								{/each}
							</li>
						{/each}
					</ul>
				</Disclosure>
				<Disclosure summary={tr('Jak to działa', 'How it works')}>
					<p class="max-w-prose text-sm text-secondary">
						{tr(
							'Sen należy do dnia pobudki, a trening do dnia rozpoczęcia. Twoje okresy mają pierwszeństwo przed danymi z urządzeń. Dzień powrotu należy jeszcze do podróży, a kolejne siedem dni jest oznaczonych jako czas po powrocie. Doctorine nie zapisuje miejsc i sama nie dodaje podróży.',
							'Sleep belongs to the day you woke up and training to the day it started. Your periods come before device data. The day you return still belongs to the trip, and the next seven days are marked as after a return. Doctorine records no places and never adds a trip by itself.'
						)}
					</p>
				</Disclosure>
			</div>
		{:else if failed}
			<ErrorState
				title={tr('Nie udało się wczytać tygodnia', 'The week could not load')}
				description={tr(
					'Sprawdź połączenie i spróbuj ponownie',
					'Check your connection and try again'
				)}
				onretry={() => load(from)}
			/>
		{:else}
			<Skeleton rows={7} label={tr('Wczytuję tydzień…', 'Loading the week…')} />
		{/if}
	</Section>

	{#if report}
		<Section
			title={tr('Okresy', 'Periods')}
			count={report.periods.length || undefined}
			description={active
				? undefined
				: tr(
						'Dziennik jest wyłączony, więc okresy można tylko przeglądać i wycofywać',
						'The journal is off, so you can only read and withdraw periods'
					)}
		>
			{#if report.periods.length}
				<ul role="list" class="periods">
					{#each report.periods as period (period.client_id)}
						<li>
							<strong>{contexts()[period.context] ?? period.context}</strong>
							<span class="text-secondary">{span(period)}</span>
							<ActionMenu
								icon="more"
								align="end"
								label={`${tr('Opcje okresu', 'Period options')}: ${contexts()[period.context] ?? period.context}, ${span(period)}`}
								items={options(period)}
							/>
						</li>
					{/each}
				</ul>
			{:else if active}
				<p class="text-secondary">
					{tr(
						'Brak okresów w tym tygodniu. Oznacz podróż, wolne albo dni w domu, aby lepiej porównywać dni.',
						'No periods this week. Mark a trip, days off or days at home to compare days better.'
					)}
				</p>
			{/if}
			{#if !active}
				<div class="mt-3">
					<Button href="/journal">{tr('Przejdź do dziennika', 'Go to the journal')}</Button>
				</div>
			{/if}
		</Section>
	{/if}
</Page>

{#if draft}
	<PeriodEditor initial={draft} {save} close={() => (draft = undefined)} />
{/if}

<ConfirmDialog
	bind:open={asking}
	title={tr('Wycofać ten okres?', 'Withdraw this period?')}
	consequence={removing
		? `${contexts()[removing.context] ?? removing.context}, ${span(removing)}. ${tr('Zniknie z widoku, a wcześniejsze wersje zostaną w historii i eksporcie', 'It leaves this view. Earlier versions stay in history and export')}`
		: ''}
	confirmLabel={tr('Wycofaj okres', 'Withdraw period')}
	failedLabel={explain}
	tone="stop"
	onconfirm={async () => {
		if (removing) await send(removing, true);
	}}
/>

<style>
	.weeks {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-2);
		margin-block-end: var(--sui-space-3);
	}
	.weeks > :global(:first-child) {
		margin-inline-start: calc(-1 * var(--sui-space-2));
	}
	.weeks input {
		inline-size: 9.5rem;
	}
	.evidence {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
		gap: var(--sui-space-4) var(--sui-space-6);
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		line-height: 1.25rem;
	}
	.evidence h4 {
		color: var(--sui-text-primary);
		font-weight: 600;
	}
	.periods li {
		display: grid;
		grid-template-columns: 9rem minmax(0, 1fr) auto;
		align-items: center;
		gap: 0 var(--sui-space-4);
		min-block-size: 2.75rem;
	}
	.periods li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	@media (max-width: 47.9375rem) {
		.periods li {
			grid-template-columns: minmax(0, 1fr) auto;
			padding-block: var(--sui-space-2);
		}
		.periods li > :nth-child(2) {
			grid-row: 2;
		}
		.periods li > :last-child {
			grid-row: 1 / span 2;
			grid-column: 2;
		}
	}
</style>

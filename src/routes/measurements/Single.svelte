<script lang="ts">
	import {
		BackLink,
		Button,
		Disclosure,
		EmptyState,
		ErrorState,
		Icon,
		Popover,
		Section,
		VisuallyHidden
	} from '@smykla-skalski/sui';
	import { afterNavigate, invalidate, onNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { getLocalTimeZone, today as todayIn } from '@internationalized/date';
	import { formatDate, relativeDay } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { measureText, metricName, sourceName } from '$lib/metrics';
	import Page from '$lib/ui/Page.svelte';
	import TrendChart from '$lib/ui/TrendChart.svelte';
	import { activityName, qualityName } from './groups';
	import {
		composition,
		history,
		isAmount,
		isGrowing,
		monthError,
		stamp,
		summary,
		training,
		valueText,
		type Measurement,
		type monthRange,
		type Sample
	} from './history';

	const uid = $props.id();

	let {
		today,
		range,
		selected,
		rows
	}: {
		today: string;
		range: ReturnType<typeof monthRange>;
		selected: Measurement;
		rows: Sample[] | null;
	} = $props();

	const metric = $derived(selected[0]);
	const unit = $derived(selected[2]);
	const name = $derived(metricName(metric));
	const days = $derived(history(range.days, selected, rows ?? []));
	const period = $derived(summary(days, selected, today));
	const fields = $derived(metric === 'session' ? training : composition);
	const current = $derived(range.month === range.current);
	const monthName = $derived.by(() => {
		const text = formatDate(range.month, 'month');
		return text.charAt(0).toLocaleUpperCase() + text.slice(1);
	});

	/** Draws minutes as hours and metres as kilometres, so the axis stops at round numbers. */
	const scale = $derived.by(() => {
		if (unit === 'm') return 1000;
		return unit === 'min' && Math.max(...period.known.map(({ value }) => value)) >= 90 ? 60 : 1;
	});
	const points = $derived(
		period.known.map(({ day, value }) => ({ date: day, value: value / scale })).toReversed()
	);
	const activities = $derived(
		new Map(
			days.map(({ day, entries }) => [
				day,
				metric === 'session'
					? [
							...new Set(
								entries.flatMap(({ row }) =>
									row.activity_category ? [activityName(row.activity_category)] : []
								)
							)
						].join(', ')
					: ''
			])
		)
	);

	const loadedMonth = $derived(range.month);
	/** Follows the loaded month and measurement, so a refresh keeps a month being typed. */
	let { month, error } = $derived({ metric, month: loadedMonth, error: '' });
	let picking = $state(false);
	let trigger = $state<HTMLButtonElement | HTMLAnchorElement | null>(null);
	let monthInput = $state<HTMLInputElement>();
	let navigation: HTMLElement;

	onNavigate(() => {
		const focused = document.activeElement;
		const browsing =
			focused && (navigation.contains(focused) || monthInput?.form?.contains(focused));
		return () => {
			if (browsing && !focused.isConnected) trigger?.focus();
		};
	});
	afterNavigate(() => {
		if (month === range.month && !error) closePicker();
	});

	function closePicker() {
		if (monthInput?.form?.contains(document.activeElement)) trigger?.focus();
		picking = false;
	}

	function submit(event: SubmitEvent) {
		const params = page.url.searchParams;
		error = monthError(month, todayIn(getLocalTimeZone()).toString().slice(0, 7));
		if (error) {
			event.preventDefault();
			monthInput?.focus();
		} else if (month === params.get('month') && metric === params.get('metric')) {
			event.preventDefault();
			closePicker();
			void invalidate('app:measurements');
		}
	}

	const link = (target: string) => `/measurements?month=${target}&metric=${metric}`;
	const coverage = $derived(
		tr(
			`${period.known.length} z ${days.length} dni z pomiarem`,
			`${period.known.length} of ${days.length} days with readings`
		)
	);
</script>

{#snippet step(target: string | null, label: string, icon: 'chevron-left' | 'chevron-right')}
	{#if target}
		<Button href={link(target)}><Icon name={icon} /><VisuallyHidden>{label}</VisuallyHidden></Button
		>
	{:else}
		<Button disabled><Icon name={icon} /><VisuallyHidden>{label}</VisuallyHidden></Button>
	{/if}
{/snippet}

{#snippet weigh()}
	<Button tone="signal" href="/weights?add">{tr('Dodaj pomiar', 'Add measurement')}</Button>
{/snippet}

<Page title={name} actions={metric === 'weight' ? weigh : undefined}>
	{#snippet kicker()}<BackLink
			href="/measurements"
			label={tr('Wszystkie pomiary', 'All measurements')}
		/>{/snippet}

	<div class="summary">
		{#if period.latest}
			<div>
				<p class="text-sm text-secondary">
					{current
						? `${tr('Ostatni pomiar', 'Latest')} · ${relativeDay(period.latest.day, today)}`
						: `${tr('Ostatni w miesiącu', 'Last in the month')} · ${formatDate(period.latest.day)}`}
				</p>
				<p class="figure">{measureText(period.latest.value, unit)}</p>
				{#if period.average !== null}
					<p class="text-sm text-secondary">
						{tr('Średnio w tym miesiącu', 'Average this month')}
						{measureText(period.average, unit)}
					</p>
				{/if}
			</div>
		{:else}<div></div>{/if}
		<nav
			bind:this={navigation}
			class="months"
			aria-label={tr('Wybór miesiąca', 'Browse months')}
			data-sveltekit-keepfocus
		>
			{@render step(range.previous, tr('Poprzedni miesiąc', 'Previous month'), 'chevron-left')}
			<Button
				bind:element={trigger}
				popovertarget={`${uid}-picker`}
				aria-expanded={picking}
				aria-label={`${tr('Wybierz miesiąc, teraz', 'Choose a month, now')} ${monthName}`}
			>
				{monthName}
				{#snippet trailing()}<Icon name="chevron-down" />{/snippet}
			</Button>
			{@render step(range.next, tr('Następny miesiąc', 'Next month'), 'chevron-right')}
		</nav>
	</div>

	<Popover
		bind:open={picking}
		anchor={trigger}
		id={`${uid}-picker`}
		align="end"
		role="dialog"
		aria-label={tr('Wybierz miesiąc', 'Choose a month')}
	>
		<form
			class="picker"
			method="GET"
			action="/measurements"
			novalidate
			onsubmit={submit}
			data-sveltekit-keepfocus
		>
			<input type="hidden" name="metric" value={metric} />
			<div class="field-label">
				<span
					><label for={`${uid}-month`}>{tr('Miesiąc', 'Month')}</label>
					<span id={`${uid}-hint`}>{tr('(RRRR-MM)', '(YYYY-MM)')}</span></span
				>
				<input
					id={`${uid}-month`}
					class="native-field"
					name="month"
					type="month"
					bind:this={monthInput}
					bind:value={month}
					aria-describedby={error ? `${uid}-error` : `${uid}-hint`}
					aria-invalid={!!error}
					oninput={() => (error = '')}
					min="0001-01"
					max={range.current}
					required
				/>
			</div>
			{#if error}<p class="text-sm text-danger" id={`${uid}-error`} role="alert">{error}</p>{/if}
			<div class="flex flex-wrap justify-end gap-2">
				{#if range.next && range.next !== range.current}
					<Button href={link(range.current)}>{tr('Ten miesiąc', 'This month')}</Button>
				{/if}
				<Button type="submit" tone="signal">{tr('Pokaż', 'Show month')}</Button>
			</div>
		</form>
	</Popover>

	{#if !rows}
		<ErrorState
			title={tr('Nie udało się wczytać historii', 'History could not load')}
			description={tr(
				'Sprawdź połączenie i spróbuj ponownie',
				'Check your connection and try again'
			)}
			onretry={() => void invalidate('app:measurements')}
			focusAfterRetry={() => trigger}
		/>
	{:else}
		<VisuallyHidden role="status">{monthName}, {coverage}</VisuallyHidden>
		{#if !period.known.length}
			<EmptyState
				title={tr('Brak pomiarów w tym miesiącu', 'No readings this month')}
				description={tr(
					'Strzałkami powyżej przejdziesz do innego miesiąca',
					'Use the arrows above to look at another month'
				)}
			>
				{#snippet action()}
					{#if !current}
						<Button href={link(range.current)}
							>{tr('Wróć do tego miesiąca', 'Back to the current month')}</Button
						>
					{:else if range.previous}
						<Button href={link(range.previous)}
							>{tr('Zobacz zeszły miesiąc', 'See the month before')}</Button
						>
					{/if}
				{/snippet}
			</EmptyState>
		{:else}
			<TrendChart
				{points}
				kind={isAmount(selected) ? 'bar' : 'line'}
				label={`${name}, ${monthName}`}
				format={(value) => measureText(value * scale, unit)}
			/>
			<Section title={tr('Dzień po dniu', 'Day by day')} description={coverage}>
				<ol role="list" class="values">
					{#each period.known as { day, value } (day)}
						<li>
							<time datetime={day} class="text-secondary">{formatDate(day, 'weekday')}</time>
							{#if activities.get(day)}<span class="text-sm text-secondary"
									>{activities.get(day)}</span
								>{/if}
							<strong>{measureText(value, unit)}</strong>
						</li>
					{/each}
				</ol>
			</Section>
			<div class="more">
				<Disclosure summary={tr('Źródła i szczegóły', 'Sources and details')}>
					<ol role="list" class="details">
						{#each days as { day, entries } (day)}
							{#if entries.length}
								<li>
									<h3><time datetime={day}>{formatDate(day)}</time></h3>
									<div class="grid gap-3">
										{#each entries as { row, parts }, i}
											<article>
												<p>
													<strong>{valueText(row)}</strong>
													<span class="text-secondary"
														>{[
															sourceName(row.source_id),
															qualityName(row.quality),
															metric === 'weight' && entries.length > 1
																? i === 0
																	? tr('wartość dnia', 'daily weight')
																	: tr('inne ważenie', 'other weigh-in')
																: '',
															metric === 'session' && row.source_id === 'garmin-personal'
																? activityName(row.activity_category)
																: ''
														]
															.filter(Boolean)
															.join(', ')}</span
													>
												</p>
												<p class="text-secondary">{stamp(row)}</p>
												{#if parts?.some(Boolean)}
													<dl>
														{#each parts as part, index}
															<div>
																<dt>{metricName(fields[index][0])}</dt>
																<dd>
																	{part
																		? [valueText(part), qualityName(part.quality)]
																				.filter(Boolean)
																				.join(', ')
																		: tr('brak', 'missing')}
																</dd>
															</div>
														{/each}
													</dl>
												{:else if row.source_id === 'garmin-personal' && metric === 'weight'}
													<p class="text-secondary">
														{tr(
															'To ważenie nie ma składu ciała',
															'This weigh-in has no body composition'
														)}
													</p>
												{:else if row.source_id === 'garmin-personal' && metric === 'session'}
													<p class="text-secondary">
														{tr(
															'Brak czasu w ruchu i efektów treningu',
															'Moving time and training effects are missing'
														)}
													</p>
												{/if}
											</article>
										{/each}
									</div>
								</li>
							{/if}
						{/each}
					</ol>
				</Disclosure>
				<Disclosure summary={tr('Jak to liczymy', 'How this is counted')}>
					<ul class="notes">
						{#if metric === 'weight'}
							<li>
								{tr(
									'Masa wpisana ręcznie ma pierwszeństwo przed odczytem z wagi.',
									'A weight added by hand takes priority over the scale.'
								)}
							</li>
							<li>
								{tr(
									'Masę tłuszczu i masę beztłuszczową liczymy z tego samego ważenia.',
									'Fat mass and fat-free mass use the weight from the same scale reading.'
								)}
							</li>
						{:else if metric.startsWith('sleep')}
							<li>
								{tr(
									'Noc należy do dnia, w którym się budzisz.',
									'A night belongs to the day you wake up.'
								)}
							</li>
						{:else if metric === 'session'}
							<li>
								{tr(
									'Wartość dnia to suma wszystkich treningów.',
									'A day adds up all its training.'
								)}
							</li>
							<li>
								{tr(
									'Rodzaj treningu z Garmina wymaga zgody na godziny snu i aktywności. Czas w ruchu, czas całkowity i efekty treningu (0–5) wymagają zgody rozszerzonej.',
									'Garmin workout type requires clock consent. Moving time, elapsed time and training effects (0–5) require extended consent.'
								)}
							</li>
							<li>
								{tr(
									'Czas regeneracji i gotowość treningowa nie są obsługiwane.',
									'Recovery time and training readiness are unsupported.'
								)}
							</li>
						{/if}
						{#if isGrowing(selected)}
							<li>
								{tr(
									'Średnia pomija dzisiejszy dzień, bo jeszcze trwa.',
									'The average leaves out today, because the day is not over.'
								)}
							</li>
						{/if}
						<li>
							{tr(
								'Dzień bez pomiaru nie liczy się jako zero.',
								'A day without a reading does not count as zero.'
							)}
						</li>
					</ul>
				</Disclosure>
			</div>
		{/if}
	{/if}
</Page>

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
	.months {
		display: flex;
		gap: var(--sui-space-1);
	}
	.months > :global(:nth-child(2)) {
		min-inline-size: 11.5rem;
		justify-content: center;
	}
	.picker {
		display: grid;
		gap: var(--sui-space-3);
		inline-size: min(18rem, 100%);
		padding: var(--sui-space-4);
	}
	.values {
		columns: 15rem;
		column-gap: var(--sui-space-8);
	}
	.values li {
		display: flex;
		align-items: baseline;
		gap: var(--sui-space-3);
		padding-block: var(--sui-space-2);
		border-block-end: var(--sui-stroke) solid var(--sui-border-divider);
		break-inside: avoid;
	}
	.values strong {
		margin-inline-start: auto;
		font-variant-numeric: tabular-nums;
		text-align: end;
	}
	.more {
		margin-block-start: var(--sui-space-6);
	}
	.details {
		display: grid;
		gap: var(--sui-space-4);
		font-size: var(--sui-font-size-control);
		font-variant-numeric: tabular-nums;
	}
	.details > li {
		display: grid;
		grid-template-columns: 8rem minmax(0, 1fr);
		gap: var(--sui-space-1) var(--sui-space-4);
	}
	.details dl {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
		gap: var(--sui-space-2) var(--sui-space-4);
		margin-block-start: var(--sui-space-2);
	}
	.details dt {
		color: var(--sui-text-secondary);
	}
	.notes {
		display: grid;
		gap: var(--sui-space-2);
		max-inline-size: 65ch;
		padding-inline-start: 1.125rem;
		list-style: disc;
	}
	@media (max-width: 47.9375rem) {
		.months {
			inline-size: 100%;
		}
		.months > :global(:nth-child(2)) {
			flex: 1;
		}
		.details > li,
		.details dl {
			grid-template-columns: 1fr;
		}
		.details dl > div {
			display: flex;
			justify-content: space-between;
			gap: var(--sui-space-4);
		}
	}
</style>

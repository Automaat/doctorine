<script lang="ts">
	import { ApiError } from '$lib/apiClient';
	import Trend, { trendLabels, trendResult } from '../journal/comparisons/Trend.svelte';
	import SourceCoverage from '../journal/comparisons/SourceCoverage.svelte';
	import { Button, Disclosure, ErrorState, Link, Section } from '@smykla-skalski/sui';
	import { lags, outcomes, type Comparison } from '$lib/comparisons';
	import { formatDate, formatDelta, formatNumber, formatRange } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { unitName } from '$lib/metrics';
	import { serverText } from '$lib/serverText';
	import { digestPeriods, readDigest } from './digest';

	let {
		account,
		end,
		today,
		shortcut = false
	}: { account: number; end: string; today: string; shortcut?: boolean } = $props();
	let weeks = $state(13);
	const periods = $derived(digestPeriods(end, today, weeks));
	const valid = $derived(
		periods.previous.from >= '0002-01-01' && periods.current.to < '9999-01-01'
	);
	const pauseKey = $derived('doctorine-plan-paused-' + account);
	let paused = $state(false);
	let enabled = $state(false);
	let failed = $state(false);
	let denied = $state(false);
	let digest = $state.raw<Awaited<ReturnType<typeof readDigest>>>();
	let request: AbortController | undefined;

	const ready = $derived(digest?.rows.find(({ state }) => state === 'ready')?.items ?? []);
	const sparse = $derived(digest?.rows.find(({ state }) => state === 'insufficient')?.items ?? []);

	function close() {
		request?.abort();
		enabled = false;
		failed = false;
		denied = false;
		digest = undefined;
	}

	$effect(() => {
		paused = !!periods.current.from && sessionStorage.getItem(pauseKey) === '1';
		return close;
	});

	function togglePlan() {
		paused = !paused;
		if (paused) sessionStorage.setItem(pauseKey, '1');
		else sessionStorage.removeItem(pauseKey);
	}

	async function openDigest() {
		close();
		enabled = true;
		request = new AbortController();
		const { signal } = request;
		try {
			const result = await readDigest(account, periods, signal, shortcut);
			if (!signal.aborted) digest = result;
		} catch (error) {
			if (signal.aborted) return;
			if (error instanceof ApiError && (error.status === 401 || error.status === 403))
				denied = true;
			else failed = true;
		} finally {
			if (!signal.aborted) request = undefined;
		}
	}

	function showEvidence(id: string) {
		const details = document.getElementById('evidence-' + id);
		if (details instanceof HTMLDetailsElement) {
			details.open = true;
			details.querySelector('summary')?.focus();
			details.scrollIntoView({ block: 'center' });
		}
	}

	function unit(q: Comparison) {
		return q.unit === 'pkt' ? tr('pkt', 'pts') : unitName(q.unit);
	}

	function difference(q: Comparison) {
		if (q.readiness !== 'ready' || q.difference == null || q.uncertainty == null) return '';
		return `${tr('różnica', 'difference')} ${formatDelta(q.difference)} ${unit(q)} ± ${formatNumber(q.uncertainty)}`;
	}

	function evidence(q: Comparison) {
		return [
			difference(q),
			`${tr('okna z wynikiem do porównania', 'usable outcome windows')} ${q.observed_days} ${tr('z', 'of')} ${q.eligible_days}`,
			`${tr('niezależne pary', 'independent pairs')} ${q.independent_pairs}`
		]
			.filter(Boolean)
			.join(' · ');
	}

	function coverage(c: Record<string, number>) {
		return [
			`${tr('dni z rutynową oceną', 'days with a routine rating')} ${c.routine ?? 0}`,
			`${tr('ze spontaniczną', 'spontaneous')} ${c.spontaneous ?? 0}`,
			`${tr('nieznane', 'unknown')} ${c.unknown ?? 0}`
		].join(' · ');
	}

	function context(offsets: string[], disturbed: number) {
		return [
			`${tr('zmiany czasu', 'clock changes')}: ${offsets.map((day) => formatDate(day)).join(', ') || tr('brak', 'none')}`,
			`${tr('dni z podróżą, wolnym lub zakłóceniem', 'days with travel, leave or a disturbance')} ${disturbed}`
		].join(' · ');
	}
</script>

<svelte:document
	onvisibilitychange={() => {
		if (document.hidden) close();
	}}
/>
<svelte:window onpagehide={close} />

{#snippet question(q: Comparison, prior: Comparison | undefined)}
	<div class="grid gap-2 text-sm">
		{#if q.trend}
			<Trend trend={q.trend} contrast={q.contrast} prior={prior?.trend} />
		{:else}
			<p>
				{serverText(q.contrast)} → {outcomes()[q.outcome] ?? q.outcome} · {lags()[q.lag]}
				{#if q.exploratory}
					· {tr('dodatkowe spojrzenie, główne okno', 'extra look, main window')}: {lags()[
						q.primary_lag
					]}{/if}
			</p>
			<p>{evidence(q)}</p>
			{#if q.exposure_days + q.reference_days > 0 && q.observed_days === 0}<p>
					{tr(
						'W żadnej grupie nie ma wyniku, który można porównać.',
						'No usable outcome in either group.'
					)}
				</p>{/if}
			{#if q.source_coverage}<SourceCoverage days={q.source_coverage} question={q.id} />{/if}
			{#if prior}
				<p class="text-secondary">
					{[
						tr('Poprzednio', 'Before'),
						prior.readiness === 'insufficient' ? tr('za mało danych', 'too little data') : '',
						evidence(prior)
					]
						.filter(Boolean)
						.join(' · ')}
				</p>
			{/if}
			{#each new Set([...q.missing, q.next]) as reason (reason)}<p>{serverText(reason)}</p>{/each}
		{/if}
		<p>
			<Link href={'/journal/comparisons?question=' + encodeURIComponent(q.id)}
				>{tr('Zobacz porównanie', 'Open comparison')} · {serverText(q.title)}</Link
			>
		</p>
	</div>
{/snippet}

<Section
	title={tr('Podsumowanie dziennika', 'Journal summary')}
	description={tr(
		'Zestawia Twoje oceny ze snem, ruchem i podróżami, bez prywatnych pytań',
		'Sets your ratings beside sleep, movement and travel, without private questions'
	)}
>
	<div class="controls">
		<label class="field-label">
			<span>{tr('Okres', 'Period')}</span>
			<select class="native-field" bind:value={weeks}>
				{#each [1, 4, 13, 26, 52] as size (size)}
					<option value={size}
						>{count(size, ['tydzień', 'tygodnie', 'tygodni'], ['week', 'weeks'])}</option
					>
				{/each}
			</select>
		</label>
		{#if enabled}
			<Button onclick={close}>{tr('Ukryj podsumowanie', 'Hide summary')}</Button>
		{:else}
			<Button disabled={!valid} onclick={openDigest}
				>{tr('Pokaż podsumowanie', 'Show summary')}</Button
			>
		{/if}
	</div>
	<p class="mt-2 text-sm text-secondary">
		{#if valid}
			{formatRange(periods.current.from, periods.current.to)}
		{:else}
			{tr(
				'Wybierz krótszy okres lub późniejszy tydzień',
				'Choose a shorter period or a later week'
			)}
		{/if}
	</p>
	{#if enabled}
		<div class="mt-4 grid gap-4">
			{#if denied}
				<p role="alert">
					{tr(
						'Brak dostępu. Sprawdź konto i aktualne zgody. Jeśli używasz przycisku z wiadomości, sprawdź też połączenie i harmonogram.',
						'Access denied. Check your account and current permissions. For a message shortcut, also check the connection and schedule.'
					)}
				</p>
			{:else if failed}
				<ErrorState
					title={tr('Nie udało się wczytać podsumowania', 'The summary could not load')}
					description={tr('Twoje dane są bezpieczne', 'Your data is safe')}
					onretry={openDigest}
				/>
			{:else if digest}
				{#if digest.observations.length}
					<section class="grid gap-2 text-sm" aria-labelledby="weekly-observations">
						<h3 id="weekly-observations" class="heading">
							{tr('Obserwacje z tego okresu', 'Observations from this period')}
						</h3>
						<p class="text-secondary">
							{tr(
								'Do trzech porównań z największą liczbą par. Podajemy różnicę między grupami i błąd standardowy. Braki w danych i przypadek mogą wpływać na wynik. Nie wskazuje on przyczyny.',
								'Up to three comparisons with the most pairs. Each shows the difference between groups and its standard error. Missing records and chance can affect the result. It does not show a cause.'
							)}
						</p>
						{#each digest.observations as { q, metric, pairs } (q.id)}
							<div class="grid gap-1">
								<p class="font-semibold">
									{serverText(q.title)} · {metric
										? trendLabels()[metric.id]
										: (outcomes()[q.outcome] ?? q.outcome)}
								</p>
								<p>
									{serverText(q.contrast)}{#if !metric}
										· {lags()[q.lag]}{/if}
								</p>
								<p class="tabular-nums">
									{metric ? trendResult(metric) : difference(q)} · {tr('pary', 'pairs')}
									{pairs}
								</p>
								<div>
									<Button tone="ghost" onclick={() => showEvidence(q.id)}
										>{tr('Sprawdź dane', 'Inspect evidence')} · {serverText(q.title)}</Button
									>
								</div>
							</div>
						{/each}
					</section>
				{/if}
				{#if ready.length}
					<div>
						<h3 class="heading">
							{tr('Gotowe porównania', 'Ready comparisons')} · {ready.length}
						</h3>
						{#each ready as { q, prior } (q.id)}
							<Disclosure
								id={'evidence-' + q.id}
								summary={serverText(q.title)}
								hint={q.trend ? undefined : difference(q)}
							>
								{@render question(q, prior)}
							</Disclosure>
						{/each}
					</div>
				{:else if sparse.length}
					<p>
						{tr(
							'Żadne porównanie nie ma jeszcze dość danych. Pomoże dłuższy okres lub regularne oceny',
							'No comparison has enough data yet. A longer period or regular ratings will help'
						)}
					</p>
				{/if}
				{#if sparse.length}
					<Disclosure
						summary={tr('Za mało danych', 'Too little data')}
						hint={count(
							sparse.length,
							['porównanie', 'porównania', 'porównań'],
							['comparison', 'comparisons']
						)}
					>
						{#each sparse as { q, prior } (q.id)}
							<Disclosure summary={serverText(q.title)}>{@render question(q, prior)}</Disclosure>
						{/each}
					</Disclosure>
				{/if}
				{#if digest.coverage}
					<Disclosure summary={tr('Skąd te liczby', 'Where these numbers come from')}>
						<div class="grid gap-2 text-sm">
							<p>{coverage(digest.coverage)}</p>
							<p>{context(digest.offsets, digest.context)}</p>
							{#if digest.previous}
								<p>
									{tr('Poprzednio', 'Before')}, {formatRange(
										periods.previous.from,
										periods.previous.to
									)} · {coverage(digest.previous.coverage)}
								</p>
								<p>
									{tr('Poprzednio', 'Before')} · {context(
										digest.previous.offsets,
										digest.previous.context
									)}
								</p>
							{/if}
							<p>
								{tr('Dni z rozpoczętą czynnością', 'Days with an activity started')}
								{digest.coverage.attempted ?? 0} · {tr(
									'próba bez rozpoczęcia',
									'tried but did not start'
								)}
								{digest.coverage.tried_not_started ?? 0} · {tr('bez próby', 'without one')}
								{digest.coverage.no_attempt ?? 0} · {tr('bez okazji', 'no opportunity')}
								{digest.coverage.no_opportunity ?? 0} · {tr('bez odpowiedzi', 'no answer')}
								{digest.coverage.attempt_missing ?? 0}.
								{tr('Brak wpisu nie jest oceną.', 'A missing entry is not a rating.')}
							</p>
							<p class="text-secondary">
								{tr(
									'Różnica to wynik pierwszej grupy minus wynik drugiej, a po ± stoi błąd standardowy. Zmiany rytmu dnia, wybiórcze wpisy i przypadek też mogą ją tłumaczyć. Porównanie nie wskazuje przyczyny.',
									'The difference is the first group minus the second, followed by its standard error. Changes in routine, selective entries and chance can explain it too. A comparison does not show a cause.'
								)}
							</p>
							<p>
								<Link href="/journal/timeline">{tr('Podróże i dni', 'Travel and days')}</Link>
							</p>
						</div>
					</Disclosure>
				{/if}
				{#if digest.locked}
					<p>
						{tr('Część pytań wymaga zgody.', 'Some questions need your consent.')}
						<Link href="/settings/privacy">{tr('Sprawdź zgody', 'Review consents')}</Link>
					</p>
				{/if}
				<p>
					<Link href="/journal/comparisons">{tr('Wszystkie porównania', 'All comparisons')}</Link>
				</p>
			{:else}
				<p role="status">{tr('Wczytywanie…', 'Loading…')}</p>
			{/if}
			<div class="plan">
				<p>
					{#if paused}
						{tr('Codzienna podpowiedź jest wstrzymana', 'The daily suggestion is paused')}
					{:else}
						{tr(
							'Na dziś: oceń energię, senność i nastrój o podobnej porze. Każdą ocenę można pominąć.',
							'For today: rate energy, sleepiness and mood at a similar time. You can skip any of them.'
						)}
						<Link href="/journal">{tr('Otwórz dziennik', 'Open journal')}</Link>
					{/if}
				</p>
				<Button tone="ghost" onclick={togglePlan}
					>{paused ? tr('Wznów', 'Resume') : tr('Wstrzymaj', 'Pause')}</Button
				>
			</div>
		</div>
	{/if}
</Section>

<style>
	.controls {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: var(--sui-space-3);
	}
	.heading {
		font-size: var(--sui-font-size-meta);
		font-weight: 600;
	}
	.plan {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-2) var(--sui-space-4);
		padding-block-start: var(--sui-space-3);
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
		font-size: var(--sui-font-size-meta);
	}
	.plan p {
		flex: 1 1 16rem;
	}
</style>

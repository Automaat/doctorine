<script lang="ts">
	import { onMount } from 'svelte';
	import {
		Button,
		Disclosure,
		EmptyState,
		ErrorState,
		FactList,
		FormError,
		Link,
		Section,
		Select,
		Skeleton
	} from '@smykla-skalski/sui';
	import {
		comparisonNeed,
		comparisons,
		lags,
		outcomes,
		type ComparisonReport,
		type Comparison,
		type ComparisonRequest,
		type Lag
	} from '$lib/comparisons';
	import { formatDate, formatRange } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { serverText } from '$lib/serverText';
	import { localTime } from '../journal';
	import { shiftDay } from '../timeline/timeline';
	import Result from './Result.svelte';
	import { comparisonSource } from './SourceCoverage.svelte';

	let { account, initial = '' }: { account: number; initial?: string } = $props();
	let catalog = $state<Pick<Comparison, 'id' | 'title' | 'private' | 'outcome'>[]>([]);
	let report = $state<ComparisonReport>();
	let question = $state('all');
	let lag = $state<Lag | ''>('');
	let pattern = $state<ComparisonRequest['pattern']>('all');
	let to = $state('');
	let from = $state('');
	let treatment = $state('');
	let paused = $state(false);
	let busy = $state(true);
	let failed = $state(false);
	let error = $state('');
	let filtering = $state(false);
	let controller: AbortController | undefined;
	const c = $derived(report?.coverage ?? {});
	const selected = $derived(catalog.find((q) => q.id === question));
	const dateView = $derived(selected?.id === 'treatment');
	const ready = $derived(report?.questions.filter((q) => q.readiness === 'ready') ?? []);
	const waiting = $derived(report?.questions.filter((q) => q.readiness === 'insufficient') ?? []);
	const locked = $derived(
		report?.questions.filter((q) => q.readiness === 'locked' && !q.private) ?? []
	);
	const hidden = $derived(catalog.filter((q) => q.private));
	const disconnected = $derived(
		waiting.filter(
			(q) => q.source_coverage && !q.source_coverage.complete && !q.source_coverage.partial
		)
	);
	/** Questions that wait for the same thing stand together, in catalog order. */
	const needs = $derived(
		grouped(
			waiting.filter((q) => !disconnected.includes(q)),
			(q) => q.next
		)
	);
	const sources = $derived(grouped(disconnected, (q) => q.source_coverage?.source ?? ''));
	const title = $derived(
		question === 'all'
			? tr('wszystkie pytania', 'all questions')
			: serverText(selected?.title ?? '').toLowerCase()
	);
	const pauseKey = () => 'doctorine-plan-paused-' + account;

	function grouped(questions: Comparison[], key: (q: Comparison) => string) {
		const groups = new Map<string, Comparison[]>();
		for (const q of questions) groups.set(key(q), [...(groups.get(key(q)) ?? []), q]);
		return [...groups].map(([need, items]) => ({ need, items }));
	}
	function titles(questions: Pick<Comparison, 'title'>[]) {
		if (questions.length < 3) return questions.map((q) => serverText(q.title)).join(', ');
		return count(
			questions.length,
			['porównanie', 'porównania', 'porównań'],
			['comparison', 'comparisons']
		);
	}
	const list = (dates: string[]) => dates.map((date) => formatDate(date, 'day')).join(', ');

	function clear() {
		controller?.abort();
		report = undefined;
		busy = false;
		treatment = '';
		error = '';
		failed = false;
	}
	function togglePlan() {
		paused = !paused;
		if (paused) sessionStorage.setItem(pauseKey(), '1');
		else sessionStorage.removeItem(pauseKey());
	}
	async function load(allow = false) {
		const choice = question;
		const date = treatment;
		clear();
		if (!from || !to || from > to || to > shiftDay(from, 365)) {
			error = tr('Wybierz okres od 1 do 366 dni', 'Choose a period of 1 to 366 days');
			filtering = true;
			return;
		}
		busy = true;
		controller = new AbortController();
		const signal = controller.signal;
		try {
			const first = !catalog.length;
			const request: ComparisonRequest = { account_id: account, from, to, question: choice };
			if (!dateView && selected?.outcome !== 'trend') {
				if (lag) request.lag = lag;
				if (pattern !== 'all') request.pattern = pattern;
			}
			if (allow && selected?.private) {
				request.private = true;
				if (dateView) request.treatment_day = date;
			}
			const result = await comparisons(request, signal);
			if (signal.aborted) return;
			if (first) {
				catalog = result.questions.map((q) => ({
					id: q.id,
					title: q.title,
					private: q.private,
					outcome: q.outcome
				}));
				if (catalog.some((q) => !q.private && q.id === initial)) {
					question = initial;
					result.questions = result.questions.filter((q) => q.id === initial);
				}
			}
			report = result;
		} catch {
			if (!signal.aborted) failed = true;
		} finally {
			if (!signal.aborted) busy = false;
		}
	}
	function select(id: string) {
		clear();
		question = id;
		lag = '';
		pattern = 'all';
		if (!selected?.private) void load();
	}
	onMount(() => {
		paused = sessionStorage.getItem(pauseKey()) === '1';
		to = shiftDay(localTime(new Date()).slice(0, 10), -1);
		from = shiftDay(to, -89);
		void load();
		return clear;
	});
</script>

<svelte:document
	onvisibilitychange={() => {
		if (document.hidden) clear();
	}}
/>
<svelte:window onpagehide={clear} />

{#snippet show()}
	<Button tone="signal" onclick={() => load()}>{tr('Pokaż wyniki', 'Show results')}</Button>
{/snippet}

{#snippet open()}
	<Button tone="signal" href="/journal">{tr('Przejdź do dziennika', 'Go to the journal')}</Button>
{/snippet}

<div>
	<Disclosure
		summary={tr('Okres i pytanie', 'Period and question')}
		hint={from ? `${formatRange(from, to)}, ${title}` : undefined}
		bind:open={filtering}
	>
		<div class="filters">
			<label class="field-label"
				><span>{tr('Pytanie', 'Question')}</span>
				<Select
					value={question}
					options={[
						{ value: 'all', label: tr('Wszystkie', 'All') },
						...catalog.map((q) => ({
							value: q.id,
							label: serverText(q.title),
							description: q.private ? tr('prywatne', 'private') : undefined
						}))
					]}
					onchange={(event) => select(event.currentTarget.value)}
				/>
			</label>
			<label class="field-label"
				><span>{tr('Od', 'From')}</span>
				<input class="native-field" type="date" bind:value={from} oninput={clear} />
			</label>
			<label class="field-label"
				><span>{tr('Do', 'To')}</span>
				<input class="native-field" type="date" bind:value={to} oninput={clear} />
			</label>
			{#if !dateView && selected?.outcome !== 'trend'}
				<label class="field-label"
					><span>{tr('Kiedy sprawdzić wynik', 'When the outcome counts')}</span>
					<Select
						bind:value={lag}
						options={[
							{ value: '', label: tr('Jak zwykle dla pytania', 'As usual for each question') },
							...Object.entries(lags()).map(([value, label]) => ({ value: value as Lag, label }))
						]}
						onchange={clear}
					/>
				</label>
				<label class="field-label"
					><span>{tr('Dni w pierwszej grupie', 'Days in the first group')}</span>
					<Select
						bind:value={pattern}
						options={[
							{ value: 'all', label: tr('Wszystkie', 'All') },
							{ value: 'isolated', label: tr('Tylko pojedyncze', 'Single days only') },
							{ value: 'run', label: tr('Tylko serie', 'Runs of days only') }
						]}
						onchange={clear}
					/>
				</label>
			{/if}
		</div>
	</Disclosure>
	{#if error}<FormError message={error} />{/if}
</div>

{#if selected?.private}
	<Section title={serverText(selected.title)}>
		<div class="grid justify-items-start gap-4">
			<p class="max-w-prose">
				{tr('To prywatne porównanie. Wynik', 'This comparison is private. Outcome')}: {(
					outcomes()[selected.outcome] ?? serverText(selected.outcome)
				).toLowerCase()}. {tr(
					'Zgoda dotyczy jednego odczytu, a zmiana wyboru lub ukrycie karty usuwa wynik.',
					'Your consent covers one read. Changing the choice or hiding this tab removes the result.'
				)}
				{#if selected.outcome === 'libido'}
					{tr('Potrzebna jest też zgoda na', 'It also needs the consent for')}
					<Link href="/settings/privacy">{tr('oceny wrażliwe', 'sensitive ratings')}</Link>.
				{/if}
			</p>
			{#if dateView}
				<label class="field-label"
					><span>{tr('Data z historii leczenia', 'Date from your treatment history')}</span>
					<input
						class="native-field"
						type="date"
						min={from}
						max={to}
						bind:value={treatment}
						oninput={() => {
							controller?.abort();
							report = undefined;
							busy = false;
						}}
					/>
				</label>
			{/if}
			<div class="flex flex-wrap gap-2">
				<Button
					tone="signal"
					loading={busy}
					disabled={dateView && !treatment}
					onclick={() => load(true)}
					>{tr('Zgadzam się na ten odczyt', 'I agree to this one read')}</Button
				>
				<Button onclick={() => select('all')}
					>{tr('Wycofaj i wróć do wszystkich', 'Withdraw and show all')}</Button
				>
			</div>
			{#if failed}
				<ErrorState
					title={tr('Nie udało się odczytać danych', 'The data could not load')}
					description={tr(
						'Sprawdź połączenie i zgódź się na odczyt jeszcze raz',
						'Check your connection and agree to the read again'
					)}
				/>
			{/if}
		</div>
		{#if report}
			{#each report.questions as q (q.id)}<Result {q} />{/each}
		{/if}
	</Section>
{:else if failed}
	<div class="mt-5">
		<ErrorState
			title={tr('Nie udało się odczytać danych', 'The data could not load')}
			description={tr(
				'Sprawdź połączenie i spróbuj ponownie',
				'Check your connection and try again'
			)}
			onretry={() => load()}
		/>
	</div>
{:else if report && question !== 'all'}
	<Section title={tr('Wybrane porównanie', 'Chosen comparison')}>
		{#each report.questions as q (q.id)}<Result {q} />{/each}
		<Button onclick={() => select('all')}>{tr('Pokaż wszystkie', 'Show all')}</Button>
	</Section>
{:else if report && !ready.length && !waiting.length && locked.length}
	<div class="mt-5">
		<EmptyState
			title={tr('Porównania potrzebują dziennika', 'Comparisons need the journal')}
			description={tr(
				`Włącz dziennik i codziennie oceniaj energię, senność i nastrój, a pojawi się tu ${count(locked.length, ['porównanie', 'porównania', 'porównań'], ['comparison', 'comparisons'])}`,
				`Turn on the journal and rate your energy, sleepiness and mood each day to fill ${count(locked.length, ['porównanie', 'porównania', 'porównań'], ['comparison', 'comparisons'])}`
			)}
			action={open}
		/>
	</div>
{:else if report}
	<Section title={tr('Gotowe', 'Ready')} count={ready.length || undefined}>
		{#if ready.length}
			<div class="results">
				{#each ready as q (q.id)}<Result {q} />{/each}
			</div>
		{:else}
			<p class="max-w-prose text-secondary">
				{tr(
					'Żadne porównanie nie ma jeszcze dość danych. Najbardziej pomaga codzienna ocena energii, senności i nastroju.',
					'No comparison has enough data yet. A daily rating of energy, sleepiness and mood helps the most.'
				)}
			</p>
		{/if}
	</Section>
	{#if waiting.length}
		<Section
			title={tr('Czego jeszcze brakuje', 'What is still missing')}
			count={waiting.length}
			description={tr(
				'Do obliczenia różnicy potrzeba co najmniej czterech par obserwacji',
				'A difference needs at least four pairs of observations'
			)}
		>
			{#each needs as { need, items } (need)}
				<Disclosure summary={comparisonNeed(need)} hint={titles(items)}>
					<div class="results">
						{#each items as q (q.id)}<Result {q} advice={false} />{/each}
					</div>
				</Disclosure>
			{/each}
			{#if sources.length}
				<Disclosure
					summary={tr('Podłącz źródło danych', 'Connect a data source')}
					hint={titles(disconnected)}
				>
					<div class="grid gap-4">
						<FactList
							layout="rows"
							facts={sources.map(({ need, items }) => ({
								label: comparisonSource(need),
								value: items.map((q) => serverText(q.title)).join(', ')
							}))}
						/>
						<div>
							<Button href="/settings/privacy">{tr('Otwórz zgody', 'Open consents')}</Button>
						</div>
					</div>
				</Disclosure>
			{/if}
		</Section>
	{/if}
{:else if busy}
	<div class="mt-5">
		<Skeleton rows={5} label={tr('Odczytuję dane…', 'Reading your data…')} />
	</div>
{:else}
	<div class="mt-5">
		<EmptyState
			title={tr('Wyniki są schowane', 'Results are hidden')}
			description={tr(
				'Zmiana ustawień lub ukrycie karty usuwa wyniki z ekranu',
				'Changing the settings or hiding this tab removes results from the screen'
			)}
			action={show}
		/>
	</div>
{/if}

{#if report && question === 'all'}
	<Section title={tr('Pozostałe', 'The rest')}>
		{#if locked.length && (ready.length || waiting.length)}
			<Disclosure summary={tr('Wymagają zgody', 'Need consent')} hint={titles(locked)}>
				<div class="grid justify-items-start gap-4">
					<p>{locked.map((q) => serverText(q.title)).join(', ')}</p>
					<Button href="/settings/privacy">{tr('Otwórz zgody', 'Open consents')}</Button>
				</div>
			</Disclosure>
		{/if}
		{#if hidden.length}
			<Disclosure summary={tr('Prywatne', 'Private')} hint={titles(hidden)}>
				<div class="grid gap-3">
					<p class="text-sm text-secondary">
						{tr(
							'Każde z nich otwierasz osobno i zgadzasz się na jeden odczyt',
							'You open each one on its own and agree to a single read'
						)}
					</p>
					<div class="flex flex-wrap gap-2">
						{#each hidden as q (q.id)}
							<Button onclick={() => select(q.id)}>{serverText(q.title)}</Button>
						{/each}
					</div>
				</div>
			</Disclosure>
		{/if}
		<Disclosure
			summary={tr('Twoje dane w tym okresie', 'Your data in this period')}
			hint={count(
				c.routine ?? 0,
				['dzień z oceną', 'dni z oceną', 'dni z oceną'],
				['day rated', 'days rated']
			)}
		>
			<div class="grid max-w-prose gap-4">
				<FactList
					layout="rows"
					facts={[
						{
							label: tr('Dni z codzienną oceną', 'Days with a daily check-in'),
							value: `${c.routine ?? 0} (${report.plan
								.map((k) => `${(outcomes()[k] ?? k).toLowerCase()} ${c[k] ?? 0}`)
								.join(', ')})`
						},
						...(c.telegram_interview
							? [
									{
										label: tr(
											'W tym dni z ankietą na Telegramie',
											'Including days with a Telegram interview'
										),
										value: String(c.telegram_interview)
									}
								]
							: []),
						{
							label: tr('Dni z innymi wpisami', 'Days with other entries'),
							value: `${c.spontaneous ?? 0} (${tr('senność', 'sleepiness')} ${c.spontaneous_sleepiness ?? 0}, ${tr('nieznany rodzaj', 'unknown type')} ${c.unknown ?? 0})`
						},
						{
							label: tr('Próba zaczęcia czynności', 'Trying to start an activity'),
							value: `${tr('zaczęta', 'started')} ${c.attempted ?? 0}, ${tr('próba bez rozpoczęcia', 'tried but did not start')} ${c.tried_not_started ?? 0}, ${tr('bez próby', 'not tried')} ${c.no_attempt ?? 0}, ${tr('bez okazji', 'no chance')} ${c.no_opportunity ?? 0}, ${tr('bez odpowiedzi', 'no answer')} ${c.attempt_missing ?? 0}`
						},
						{
							label: tr('Dni z pomiarem', 'Days with a measurement'),
							value: `${tr('sen', 'sleep')} ${c.sleep ?? 0}, ${tr('kroki', 'steps')} ${c.steps ?? 0}, ${tr('trening', 'training')} ${c.training ?? 0}, HRV ${c.hrv ?? 0}`
						},
						{
							label: tr('Zmiany strefy czasowej', 'Time zone changes'),
							value: list(report.offset_days) || tr('brak', 'none')
						},
						{
							label: tr(
								'Podróże, wolne i inne szczególne dni',
								'Trips, days off and other special days'
							),
							value: list(report.context_days) || tr('brak', 'none')
						}
					]}
				/>
				<p class="text-sm text-secondary">
					{tr('Brak wpisu nie jest oceną.', 'A missing entry is not a rating.')}
				</p>
			</div>
		</Disclosure>
		<Disclosure summary={tr('Jak to liczymy', 'How we count')}>
			<div class="grid max-w-prose gap-3 text-sm text-secondary">
				<p>
					{tr(
						'Różnica to średnia z par: pierwsza grupa minus druga. Bierzemy pierwszą codzienną ocenę z danego dnia i łączymy ją z najbliższym podobnym dniem, czyli z tego samego typu dnia i podobnej pory. Serię dni liczymy raz, a pory roku raz na tydzień. Okresy się nie nakładają.',
						'A difference is the mean over pairs: the first group minus the second. We take the first daily check-in of a day and match it with the nearest similar day, meaning the same type of day and a similar time. A run of days counts once and seasons count once a week. Periods never overlap.'
					)}
				</p>
				<p>
					{tr(
						'Sen porównujemy ze średnią z co najmniej 7 nocy z ostatnich 28 dni.',
						'Sleep is compared with your average of at least 7 nights from the last 28 days.'
					)}
				</p>
				<p>
					{tr(
						'Różnica może wynikać z rytmu dnia, innych zajęć, pominiętych wpisów albo przypadku. Błąd standardowy nie obejmuje wszystkich tych powodów. Porównania nie ustalają przyczyny i nie są diagnozą.',
						'A difference can come from your routine, other activities, skipped entries or chance. The standard error does not cover all of these. Comparisons do not establish a cause and are not a diagnosis.'
					)}
				</p>
			</div>
		</Disclosure>
	</Section>
{/if}

<Section
	title={tr('Codzienny plan', 'Daily plan')}
	description={paused
		? tr(
				'Wstrzymany w tej karcie. Zgody i powiadomienia działają bez zmian',
				'Paused in this tab. Consents and notifications stay as they are'
			)
		: tr(
				'Raz dziennie, o podobnej porze, oceń energię, senność i nastrój',
				'Once a day, at a similar time, rate your energy, sleepiness and mood'
			)}
>
	<div class="flex flex-wrap gap-2">
		{#if !paused}<Button href="/journal">{tr('Otwórz dziennik', 'Open the journal')}</Button>{/if}
		<Button tone={paused ? 'default' : 'ghost'} onclick={togglePlan}
			>{paused
				? tr('Wznów plan', 'Resume the plan')
				: tr('Wstrzymaj plan', 'Pause the plan')}</Button
		>
	</div>
</Section>

<style>
	.filters {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
		gap: var(--sui-space-4) var(--sui-space-3);
	}
	.results > :global(.result + .result) {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.results > :global(.result:first-child) {
		padding-block-start: 0;
	}
</style>

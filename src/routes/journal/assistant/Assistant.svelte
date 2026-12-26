<script lang="ts">
	import { onMount } from 'svelte';
	import {
		Button,
		Disclosure,
		EmptyState,
		FactList,
		Section,
		Select,
		Skeleton
	} from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { comparisonUnit, publicComparisons } from '$lib/comparisons';
	import { habits, type Preset } from '$lib/experiments';
	import { formatDate, formatNumber } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { serverText } from '$lib/serverText';
	import { localTime, scales, type Entry } from '../journal';
	import { shiftDay } from '../timeline/timeline';
	import Result from '../comparisons/Result.svelte';
	import Rating from '../Rating.svelte';
	import Score from '../Score.svelte';
	import { evidence, followUp, type Evidence } from './inference';

	let { account }: { account: number } = $props();
	let enabled = $state(false);
	let paused = $state(false);
	let busy = $state(false);
	let denied = $state(false);
	let message = $state('');
	let presetMessage = $state('');
	let saveState = $state<'idle' | 'unconfirmed' | 'conflict'>('idle');
	let history = $state.raw<Evidence>();
	let day = $state('');
	let offered = $state(false);
	let asking = $state(false);
	let rating = $state<number>();
	let draft = $state.raw<Entry>();
	let selected = $state('');
	let habit = $state<Preset['habit']>();
	let controller: AbortController | undefined;
	const prompt = $derived(history && followUp(history));
	const c = $derived(history?.coverage);
	const result = $derived(history?.questions.find((q) => q.id === selected));
	const uneven = $derived(
		result ? result.exposure_days + result.reference_days - result.observed_days : 0
	);
	const pauseKey = () => 'doctorine-plan-paused-' + account;
	const offerKey = () => 'doctorine-assistant-day-' + account;
	const today = () => localTime(new Date()).slice(0, 10);

	function clear() {
		controller?.abort();
		enabled = busy = asking = denied = false;
		history = draft = rating = habit = undefined;
		selected = message = presetMessage = day = '';
		saveState = 'idle';
	}
	onMount(() => {
		paused = sessionStorage.getItem(pauseKey()) === '1';
		return clear;
	});

	function togglePause() {
		clear();
		paused = !paused;
		if (paused) sessionStorage.setItem(pauseKey(), '1');
		else sessionStorage.removeItem(pauseKey());
	}

	function unavailable() {
		clear();
		denied = true;
	}

	async function readHistory(signal: AbortSignal) {
		const to = shiftDay(day, -1);
		const from = shiftDay(to, -89);
		const report = await publicComparisons(account, from, to, signal);
		if (!signal.aborted) return evidence(report, from, to);
	}

	async function enable() {
		clear();
		enabled = true;
		busy = true;
		day = today();
		offered = sessionStorage.getItem(offerKey()) === day;
		controller = new AbortController();
		const { signal } = controller;
		try {
			const fresh = await readHistory(signal);
			if (signal.aborted) return;
			history = fresh;
			if (!history) unavailable();
		} catch {
			if (!signal.aborted) unavailable();
		} finally {
			if (!signal.aborted) busy = false;
		}
	}

	/** Reads everything again first, because access today says nothing about older grants. */
	async function ask() {
		if (!controller || busy || offered || paused || !history) return;
		const { signal } = controller;
		busy = true;
		message = '';
		history = undefined;
		try {
			const current = await publicComparisons(account, day, day, signal);
			if (signal.aborted) return;
			const check = evidence(current, day, day);
			if (!check || day !== today()) return unavailable();
			const fresh = await readHistory(signal);
			if (signal.aborted) return;
			if (!fresh || day !== today()) return unavailable();
			if (!fresh.questions.some((q) => q.id === selected)) selected = '';
			history = fresh;
			if (!prompt || !check.plan.includes(prompt.field)) return unavailable();
			offered = true;
			if (check.coverage.routine) {
				message = tr(
					'Dzisiejsza ocena już jest w dzienniku. Resztę pytań możesz pominąć.',
					'Your check-in for today is already in the journal. You can skip the rest.'
				);
				return;
			}
			sessionStorage.setItem(offerKey(), day);
			asking = true;
		} catch {
			if (!signal.aborted) unavailable();
		} finally {
			if (!signal.aborted) busy = false;
		}
	}

	function preview() {
		if (!prompt || !rating || busy) return;
		if (day !== today()) return clear();
		draft = {
			source: 'doctorine',
			client_id: 'assistant-' + day,
			revision: 1,
			observed_at: localTime(new Date()),
			kind: 'check_in',
			provenance: 'routine',
			scores: { [prompt.field]: rating }
		};
	}

	/** Names the owner, because a visible view can outlive a session change in another window. */
	const ownerFetch: typeof fetch = (input, init) => {
		const headers = new Headers(init?.headers);
		headers.set('x-doctorine-assistant-owner', String(account));
		return fetch(input, { ...init, headers });
	};

	async function confirm() {
		if (!controller || !draft || busy) return;
		if (day !== today()) return clear();
		const { signal } = controller;
		busy = true;
		message = '';
		try {
			await api.post(
				'/api/journal',
				{ account_id: account, entry: draft },
				{ signal, fetch: ownerFetch }
			);
			if (signal.aborted) return;
			asking = false;
			rating = draft = undefined;
			saveState = 'idle';
			message = tr(
				'Zapisano. W dzienniku możesz poprawić lub wycofać ten wpis.',
				'Saved. You can correct or withdraw this entry in the journal.'
			);
		} catch (error) {
			if (signal.aborted) return;
			if (error instanceof ApiError && error.status === 409) {
				asking = false;
				rating = draft = undefined;
				saveState = 'conflict';
				return;
			}
			if (error instanceof ApiError && error.status < 500) return unavailable();
			saveState = 'unconfirmed';
		} finally {
			if (!signal.aborted) busy = false;
		}
	}

	async function suggest() {
		if (!controller || busy) return;
		const { signal } = controller;
		presetMessage = '';
		busy = true;
		try {
			const options = await api.get<{ available: Preset[] }>('/api/experiments/presets', {
				signal,
				fetch: ownerFetch
			});
			if (signal.aborted) return;
			habit = options.available.find((p) =>
				['walk', 'screens', 'reading'].includes(p.habit)
			)?.habit;
			if (!habit)
				presetMessage = tr(
					'Nie ma teraz nawyku, który pasuje do Twojego profilu',
					'No habit fits your profile right now'
				);
		} catch (error) {
			if (signal.aborted) return;
			if (error instanceof ApiError && (error.status === 401 || error.status === 403))
				return unavailable();
			presetMessage = tr(
				'Nie udało się wczytać nawyków. Spróbuj ponownie',
				'The habits could not load. Try again'
			);
		} finally {
			if (!signal.aborted) busy = false;
		}
	}
</script>

<svelte:document
	onvisibilitychange={() => {
		if (document.hidden) clear();
	}}
/>
<svelte:window onpagehide={clear} />

{#snippet turnOn()}
	<Button tone="signal" onclick={enable}
		>{denied
			? tr('Spróbuj ponownie', 'Try again')
			: tr('Włącz asystenta', 'Turn on the assistant')}</Button
	>
{/snippet}

{#snippet turnOff()}
	<Button tone="ghost" onclick={clear}>{tr('Wyłącz i wyczyść', 'Turn off and clear')}</Button>
{/snippet}

{#if !paused && !enabled}
	<div class="grid gap-3">
		{#if denied}
			<div role="status">
				<EmptyState
					title={tr('Brak dostępu do porównań', 'No access to comparisons')}
					description={tr(
						'Sprawdź, czy dziennik jest włączony i czy działa połączenie. Energię, senność i nastrój możesz też ocenić tylko dla siebie, bez zapisu',
						'Check that the journal is on and that you are connected. You can still rate your energy, sleepiness and mood for yourself, without saving'
					)}
					action={turnOn}
				/>
			</div>
		{:else}
			<EmptyState
				title={tr('Asystent jest wyłączony', 'The assistant is off')}
				description={tr(
					'Włączasz go tylko na ten widok. Przeczyta porównania z 90 dni, bez prywatnych pytań i dokumentów, i wybierze jedno pytanie na dziś',
					'You turn it on for this view only. It reads 90 days of comparisons, without private questions or documents, and picks one question for today'
				)}
				action={turnOn}
			/>
		{/if}
		<Disclosure summary={tr('Co robi asystent', 'What the assistant does')}>
			<p class="max-w-prose text-sm text-secondary">
				{tr(
					'Liczy wszystko w tej przeglądarce i niczego nie wysyła na zewnątrz. Przed pytaniem sprawdza, czy dzisiejsza ocena już jest w dzienniku. Ocenę zapisuje dopiero po Twoim potwierdzeniu. Ukrycie karty wyłącza go i czyści ekran.',
					'It works everything out in this browser and sends nothing elsewhere. Before asking, it checks whether today is already rated. It saves a rating only after you confirm it. Hiding this tab turns it off and clears the screen.'
				)}
			</p>
		</Disclosure>
	</div>
{/if}

{#if enabled}
	<Section title={tr('Pytanie na dziś', 'Question for today')} actions={turnOff}>
		{#if !history || !c}
			<Skeleton rows={2} label={tr('Proszę czekać…', 'Please wait…')} />
		{:else}
			<div class="grid justify-items-start gap-4">
				{#if saveState === 'conflict'}
					<p role="status" class="max-w-prose">
						{tr(
							'Dzisiejsza ocena już istnieje lub została wycofana, więc ta odpowiedź się nie zapisała. Zmienisz ją w dzienniku.',
							'A rating for today already exists or was withdrawn, so this answer was not saved. You can change it in the journal.'
						)}
					</p>
					<Button href="/journal">{tr('Otwórz dziennik', 'Open the journal')}</Button>
				{:else if prompt && asking}
					{#if draft && rating}
						<div class="answer">
							<Score label={scales()[prompt.field]} value={rating} />
						</div>
						{#if saveState === 'unconfirmed'}
							<p role="status" class="max-w-prose">
								{tr(
									'Nie wiadomo, czy ocena się zapisała. Sprawdź dziennik albo zapisz ją jeszcze raz, na pewno się nie powtórzy.',
									'The save is not confirmed. Check the journal or save it again, it will not repeat.'
								)}
							</p>
						{/if}
					{:else}
						<div class="answer"><Rating field={prompt.field} bind:value={rating} /></div>
					{/if}
					<div class="flex flex-wrap gap-2">
						{#if draft}
							<Button loading={busy} tone="signal" onclick={confirm}
								>{saveState === 'unconfirmed'
									? tr('Zapisz jeszcze raz', 'Save again')
									: tr('Potwierdź i zapisz', 'Confirm and save')}</Button
							>
							{#if saveState === 'unconfirmed'}
								<Button href="/journal">{tr('Otwórz dziennik', 'Open the journal')}</Button>
							{/if}
							<Button
								disabled={busy || saveState === 'unconfirmed'}
								onclick={() => {
									draft = undefined;
								}}>{tr('Zmień', 'Change')}</Button
							>
						{:else}
							<Button tone="signal" disabled={!rating || busy} onclick={preview}
								>{tr('Dalej', 'Next')}</Button
							>
						{/if}
						<Button
							tone="ghost"
							disabled={busy || saveState === 'unconfirmed'}
							onclick={() => {
								asking = false;
								draft = rating = undefined;
							}}>{tr('Pomiń dzisiaj', 'Skip today')}</Button
						>
					</div>
				{:else if prompt && !offered}
					<Button tone="signal" loading={busy} onclick={ask}
						>{tr('Pokaż pytanie', 'Show the question')}</Button
					>
				{:else if message}
					<p role="status">{message}</p>
				{:else}
					<p>{tr('Na dziś to wszystko', 'That is all for today')}</p>
				{/if}
			</div>
			<div class="mt-3">
				{#if prompt && asking}
					<Disclosure summary={tr('Dlaczego to pytanie?', 'Why this question?')}>
						<p class="max-w-prose text-sm text-secondary">
							{tr(
								`To jedna z najrzadszych ocen w planie, zapisana w ${count(prompt.days, ['dniu', 'dniach', 'dniach'], ['day', 'days'])} z ostatnich 90.`,
								`This is one of the rarest ratings in the plan, saved on ${count(prompt.days, ['dniu', 'dniach', 'dniach'], ['day', 'days'])} of the last 90.`
							)}
							{#if prompt.best}
								{tr('Pomoże też w porównaniu', 'It also helps the comparison')} „{serverText(
									prompt.best.title
								)}” ({tr('błąd standardowy', 'standard error')}
								{formatNumber(prompt.best.uncertainty ?? 0)}
								{comparisonUnit('pkt')}), {tr(
									'choć jedna odpowiedź nie gwarantuje nowej pary.',
									'though one answer does not guarantee a new pair.'
								)}
							{:else}
								{tr(
									'Przy remisie decyduje kolejność z planu.',
									'The order of the plan breaks a tie.'
								)}
							{/if}
						</p>
					</Disclosure>
				{/if}
				<Disclosure
					summary={tr('Twoje oceny z 90 dni', 'Your ratings over 90 days')}
					hint={count(
						c.routine,
						['dzień z oceną', 'dni z oceną', 'dni z oceną'],
						['day rated', 'days rated']
					)}
				>
					<div class="grid max-w-prose gap-3">
						<FactList
							facts={history.plan.map((f) => ({ label: scales()[f], value: `${c[f]}/90` }))}
						/>
						<FactList
							facts={[
								{
									label: tr('Dni z innymi wpisami', 'Days with other entries'),
									value: String(c.spontaneous)
								},
								{
									label: tr('Dni z nieznanym rodzajem wpisu', 'Days with an unknown entry type'),
									value: String(c.unknown)
								},
								{ label: tr('Czynność zaczęta', 'Activity started'), value: String(c.attempted) },
								{
									label: tr('Próba bez rozpoczęcia', 'Tried but did not start'),
									value: String(c.tried_not_started)
								},
								{ label: tr('Bez próby', 'Not tried'), value: String(c.no_attempt) },
								{ label: tr('Bez okazji', 'No chance'), value: String(c.no_opportunity) },
								{
									label: tr('Bez odpowiedzi o próbę', 'No answer about trying'),
									value: String(c.attempt_missing)
								}
							]}
						/>
						<p class="text-sm text-secondary">
							{tr(
								'Liczymy dni, nie kliknięcia. Pominięta ocena to brak danych, a nie zero. Przyjemność ocenia się tylko po zaczętej czynności.',
								'We count days, not taps. A skipped rating is missing data, not zero. Enjoyment is rated only after an activity started.'
							)}
						</p>
					</div>
				</Disclosure>
			</div>
		{/if}
	</Section>
{/if}

{#if history}
	<Section title={tr('Co widać w porównaniach', 'What comparisons show')}>
		<div class="grid gap-3">
			<label class="field-label choice"
				><span>{tr('Porównanie', 'Comparison')}</span>
				<Select
					bind:value={selected}
					options={[
						{ value: '', label: tr('Wybierz porównanie', 'Choose a comparison') },
						...history.questions.map((q) => ({
							value: q.id,
							label: serverText(q.title),
							description:
								q.readiness === 'ready'
									? tr('gotowe', 'ready')
									: tr('za mało danych', 'not enough data')
						}))
					]}
				/>
			</label>
			{#if result}
				<div>
					<Result q={result} />
					<Disclosure summary={tr('Na co uważać', 'What to keep in mind')}>
						<div class="grid max-w-prose gap-3 text-sm text-secondary">
							<p>
								{tr(
									'Porównanie nie ustala przyczyny. Wynik mogą tłumaczyć inne obowiązki, zmiana pory wpisów lub brak ocen w nietypowe dni. Sąsiednie dni są do siebie podobne, dlatego łączymy rozdzielone okresy.',
									'A comparison does not establish a cause. Other duties, a changed time of entries or missing ratings on unusual days can explain the result. Neighbouring days are alike, so we pair separate periods.'
								)}
							</p>
							<FactList
								facts={[
									...(result.readiness === 'ready'
										? [
												{
													label: tr('Okresy bez dość ocen', 'Periods without enough ratings'),
													value: String(uneven)
												}
											]
										: []),
									{
										label: tr('Zmiany strefy czasowej', 'Time zone changes'),
										value:
											history.offsetDays.map((date) => formatDate(date, 'day')).join(', ') ||
											tr('brak', 'none')
									},
									{
										label: tr('Dni szczególne, na przykład podróże', 'Special days, such as trips'),
										value: String(history.contextDays.length)
									}
								]}
							/>
						</div>
					</Disclosure>
				</div>
				<div>
					<Button href={'/journal/comparisons?question=' + encodeURIComponent(result.id)}
						>{tr('Otwórz to porównanie', 'Open this comparison')}</Button
					>
				</div>
			{/if}
		</div>
	</Section>

	<Section
		title={tr('Pomysł na nawyk', 'A habit to try')}
		description={habit
			? undefined
			: tr(
					'Propozycja czterotygodniowej próby, którą zaczynasz w zakładce Nawyki',
					'A four-week trial that you start yourself on the Habits page'
				)}
	>
		{#if habit}
			<div class="grid justify-items-start gap-3">
				<p class="font-semibold">{habits()[habit]}</p>
				<p class="max-w-prose text-secondary">
					{tr(
						'Przez 4 tygodnie porównasz zwykły rytm z tą zmianą, a rano ocenisz energię od 1 do 10. To pomysł do sprawdzenia, nie zalecenie.',
						'For 4 weeks you compare your usual routine with this change and rate your energy from 1 to 10 each morning. It is an idea to test, not advice.'
					)}
				</p>
				<Button href="/experiments">{tr('Przejdź do nawyków', 'Go to habits')}</Button>
			</div>
		{:else}
			<Button disabled={busy} onclick={suggest}>{tr('Zaproponuj nawyk', 'Suggest a habit')}</Button>
			{#if presetMessage}<p role="status" class="mt-3 text-secondary">{presetMessage}</p>{/if}
		{/if}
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
				'Asystent i porównania przypominają o jednej ocenie dziennie',
				'The assistant and comparisons suggest one rating a day'
			)}
>
	<Button onclick={togglePause}
		>{paused ? tr('Wznów plan', 'Resume the plan') : tr('Wstrzymaj plan', 'Pause the plan')}</Button
	>
</Section>

<style>
	.answer {
		inline-size: min(100%, 26rem);
	}
	.choice {
		max-inline-size: 26rem;
	}
</style>

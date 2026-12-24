<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, Section } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { outcomes, publicComparisons } from '$lib/comparisons';
	import { habits, type Preset } from '$lib/experiments';
	import { localTime, scales, type Entry } from '../journal';
	import { shiftDay } from '../timeline/timeline';
	import Result from '../comparisons/Result.svelte';
	import Rating from '../Rating.svelte';
	import { evidence, followUp, type Evidence } from './inference';

	let { account }: { account: number } = $props();
	let enabled = $state(false);
	let paused = $state(false);
	let busy = $state(false);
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
	const pauseKey = () => 'doctorine-plan-paused-' + account;
	const offerKey = () => 'doctorine-assistant-day-' + account;
	const today = () => localTime(new Date()).slice(0, 10);

	function clear() {
		controller?.abort();
		enabled = busy = asking = false;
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
		message =
			'Brak dostępu do porównań. Sprawdź zgodę na dziennik i połączenie. Bez aktualnych danych nie interpretuję wyników.';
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

	async function ask() {
		if (!controller || busy || offered || paused || !history) return;
		const { signal } = controller;
		busy = true;
		message = '';
		// Today's journal access says nothing about grants behind the earlier estimates.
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
				message = 'Masz już dzisiaj rutynowy wpis. Pozostałe oceny możesz pominąć.';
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

	// A still-visible view can outlive a session change in another window.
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
			message = 'Zapisano. W dzienniku możesz zmienić lub wycofać wpis.';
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
			if (!habit) presetMessage = 'Nie ma dostępnej propozycji zgodnej z preferencjami.';
		} catch (error) {
			if (signal.aborted) return;
			if (error instanceof ApiError && (error.status === 401 || error.status === 403))
				return unavailable();
			presetMessage = 'Nie udało się pobrać nawyków. Spróbuj ponownie.';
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

<Section title="Dostęp w tej karcie">
	<div class="space-y-3">
		<p>
			Asystent analizuje w przeglądarce porównania z 90 zakończonych dni. Pomija prywatne pytania i
			nie czyta dokumentów. Przed pytaniem sprawdza, czy masz już dziś rutynowy wpis. Nie wysyła
			wiadomości. Ukrycie karty wyłącza asystenta.
		</p>
		<div class="flex flex-wrap gap-2">
			{#if enabled}
				<Button onclick={clear}>Wycofaj zgodę i wyczyść</Button>
			{:else if !paused}
				<Button tone="signal" onclick={enable}>Włącz asystenta na ten widok</Button>
			{/if}
			<Button onclick={togglePause}>{paused ? 'Wznów plan' : 'Wstrzymaj plan'}</Button>
		</div>
		{#if paused}<p>Plan wstrzymany w tej karcie. Zgody i powiadomienia pozostają bez zmian.</p>{/if}
		{#if busy}<p role="status">Proszę czekać…</p>{/if}
		{#if message}<p role="status">{message}</p>{/if}
		{#if !enabled && !paused && message}
			<p>
				Bez połączenia możesz samodzielnie ocenić energię, senność lub nastrój o zwykłej porze.
				Pomiń dowolną ocenę. Nic nie zapisuję ani nie wysyłam później.
			</p>
		{/if}
	</div>
</Section>

{#if history && c}
	<Section title="Plan na dziś">
		<div class="space-y-3">
			<p>
				{history.from} – {history.to} · Dni z rutynowym wpisem {c.routine}/90 · Spontaniczne {c.spontaneous}
				· Bez informacji o rodzaju wpisu {c.unknown}
			</p>
			<p>{history.plan.map((f) => scales[f] + ' ' + c[f] + '/90').join(' · ')}</p>
			<p>
				Jedna rutynowa ocena o podobnej porze. Spontaniczne wpisy są osobno. Kolejne kliknięcia nie
				dodają dni.
			</p>
			{#if saveState === 'conflict'}
				<p role="status">
					Dzisiejszy wpis asystenta już istnieje lub został wycofany. Ta odpowiedź nie została
					zapisana. Sprawdź historię w dzienniku, aby zmienić wpis lub dodać nowy.
				</p>
				<Button href="/journal">Otwórz dziennik</Button>
			{:else if prompt && asking}
				<p>
					{scales[prompt.field]} — {prompt.days} dni z oceną. To jedna z najrzadziej uzupełnianych ocen
					w planie.
				</p>
				{#if prompt.best}
					<p>
						Przy podobnym pokryciu uwzględniam niepewność porównania „{prompt.best.title}” (błąd
						standardowy {prompt.best.uncertainty?.toLocaleString('pl')} pkt). Pojedyncza odpowiedź nie
						gwarantuje nowej pary.
					</p>
				{:else}
					<p>Wybieram na podstawie liczby dni z oceną. Przy remisie zachowuję kolejność planu.</p>
				{/if}
				{#if draft}
					<p>Rutynowy wpis · {draft.observed_at} · {scales[prompt.field]} {rating}/5</p>
					{#if saveState === 'unconfirmed'}
						<p role="status">
							Nie potwierdzono zapisu. Odpowiedź mogła już trafić do dziennika. Sprawdź tam wpis lub
							ponów ten sam zapis.
						</p>
						<Button href="/journal">Otwórz dziennik</Button>
					{/if}
					<Button disabled={busy} tone="signal" onclick={confirm}>
						{saveState === 'unconfirmed' ? 'Ponów ten sam zapis' : 'Potwierdź i zapisz'}
					</Button>
					<Button
						disabled={busy || saveState === 'unconfirmed'}
						onclick={() => {
							draft = undefined;
						}}>Edytuj</Button
					>
				{:else}
					<Rating field={prompt.field} bind:value={rating} />
					<Button disabled={!rating || busy} onclick={preview}>Sprawdź odpowiedź</Button>
				{/if}
				<Button
					disabled={busy || saveState === 'unconfirmed'}
					onclick={() => {
						asking = false;
						draft = rating = undefined;
					}}>Pomiń dzisiaj</Button
				>
			{:else if prompt && !offered}
				<Button disabled={busy} onclick={ask}>Pokaż jedno pytanie</Button>
			{:else}
				<p>Na dziś to wszystko.</p>
			{/if}
			<details>
				<summary>Chęć działania i przyjemność</summary>
				<p>
					Senność i chęć działania to różne oceny. Przyjemność po rozpoczęciu wymaga próby i osobnej
					odpowiedzi. Pominięcie nie oznacza zera.
				</p>
				<p>
					Dni z próbą {c.attempted} · Bez próby {c.no_attempt} · Bez okazji {c.no_opportunity} · Bez odpowiedzi
					o próbie {c.attempt_missing}
				</p>
			</details>
		</div>
	</Section>

	<Section title="Co pokazują porównania?">
		<div class="space-y-3">
			<label class="field-label"
				>Porównanie
				<select class="native-field" bind:value={selected}>
					<option value="">Wybierz porównanie</option>
					{#each history.questions as q}
						<option value={q.id}
							>{q.title} · {q.readiness === 'ready' ? 'gotowe' : 'za mało danych'}</option
						>
					{/each}
				</select>
			</label>
			{#if result}
				<Result q={result} />
				{#if result.readiness === 'ready'}
					<p>
						{outcomes[result.outcome]} ·
						{#if result.difference === 0}
							Średnia różnica między grupami wyniosła zero.
						{:else if (result.difference ?? 0) > 0}
							W pierwszej grupie średni wynik był wyższy niż w grupie odniesienia.
						{:else}
							W pierwszej grupie średni wynik był niższy niż w grupie odniesienia.
						{/if}
						Okna bez wystarczającej liczby ocen wśród określonych grup —
						{result.exposure_days + result.reference_days - result.observed_days}.
					</p>
					<p>
						Różnica to średnia z par, pierwsza grupa minus odniesienie. Błąd standardowy opisuje
						niepewność tej średniej. Sąsiednie dni mogą być zależne, dlatego porównujemy rozdzielone
						okresy.
					</p>
				{/if}
				<p>
					Dni ze zmianą przesunięcia UTC — {history.offsetDays.join(', ') ||
						'brak danych o zmianach'}. Zmiana czasu nie potwierdza podróży.
				</p>
				<p>
					Kontekst lub zakłócenia w {history.contextDays.length} dniach. Wynik mogą tłumaczyć inne obowiązki,
					zmiana pory wpisów lub brak ocen w nietypowe dni. Porównanie nie ustala przyczyny.
				</p>
				<Button href={'/journal/comparisons?question=' + encodeURIComponent(result.id)}
					>Otwórz porównanie</Button
				>
			{/if}
		</div>
	</Section>

	<Section title="Pomysł na eksperyment">
		<div class="space-y-3">
			{#if habit}
				<p>
					{habits[habit]} · Przez 4 tygodnie porównaj zwykły rytm z tą zmianą. Zapisuj poranną energię
					(1–10) następnego dnia, osobno od dziennika.
				</p>
				<p>To hipoteza do sprawdzenia. Wybierz tę zmianę w planie i potwierdź rozpoczęcie.</p>
				<Button href="/experiments">Przejdź do eksperymentów</Button>
			{:else}
				<Button disabled={busy} onclick={suggest}>Sprawdź dostępne nawyki</Button>
				{#if presetMessage}<p role="status">{presetMessage}</p>{/if}
			{/if}
		</div>
	</Section>
{/if}

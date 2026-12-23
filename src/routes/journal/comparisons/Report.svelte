<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, Section, FormError } from '@smykla-skalski/sui';
	import {
		comparisons,
		publicComparisons,
		lags,
		outcomes,
		type ComparisonReport,
		type Comparison,
		type ComparisonRequest,
		type Lag
	} from '$lib/comparisons';
	import { localTime } from '../journal';
	import { shiftDay } from '../timeline/timeline';
	import Result from './Result.svelte';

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
	let busy = $state(false);
	let error = $state('');
	let controller: AbortController | undefined;
	const c = $derived(report?.coverage ?? {});
	const selected = $derived(catalog.find((q) => q.id === question));
	const dateView = $derived(selected?.id === 'treatment');
	const pauseKey = () => 'doctorine-plan-paused-' + account;

	function clear() {
		controller?.abort();
		report = undefined;
		busy = false;
		treatment = '';
		error = '';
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
			error = 'Wybierz zakres od 1 do 366 dni.';
			return;
		}
		busy = true;
		controller = new AbortController();
		const signal = controller.signal;
		try {
			const first = !catalog.length;
			const request: ComparisonRequest = { account_id: account, from, to, question: choice };
			if (!dateView) {
				if (lag) request.lag = lag;
				if (pattern !== 'all') request.pattern = pattern;
			}
			if (allow && selected?.private) {
				request.private = true;
				if (dateView) request.treatment_day = date;
			}
			const result = first
				? await publicComparisons(account, from, to, signal)
				: await comparisons(request, signal);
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
			if (!signal.aborted) error = 'Nie udało się odczytać danych. Spróbuj ponownie.';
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
<Section title="Plan na dziś">
	<div class="space-y-3">
		{#if paused}<p>Plan wstrzymany w tej karcie.</p>
		{:else}
			<p>
				Raz dziennie o podobnej porze oceń energię, senność i nastrój. Każdą odpowiedź możesz
				pominąć. Pozostałe obserwacje są opcjonalne.
			</p>
			<Button href="/journal">Otwórz dziennik</Button>
		{/if}
		<Button onclick={togglePlan}>{paused ? 'Wznów plan' : 'Wstrzymaj plan'}</Button>
		<p class="text-sm">Pauza ukrywa plan w tej karcie. Nie zmienia zgód ani powiadomień.</p>
	</div>
</Section>

<Section title="Porównaj dni">
	<div class="space-y-4">
		<div class="grid gap-3 sm:grid-cols-2">
			<label
				>Pytanie
				<select value={question} onchange={(e) => select(e.currentTarget.value)}>
					<option value="all">Wszystko</option>
					{#each catalog as q}<option value={q.id}>{q.title}{q.private ? ' · prywatne' : ''}</option
						>{/each}
				</select>
			</label>
			{#if !dateView}
				<label
					>Okno wyniku
					<select bind:value={lag} onchange={clear}>
						<option value="">Główne dla każdego pytania</option>
						{#each Object.entries(lags) as [key, title]}<option value={key}>{title}</option>{/each}
					</select>
				</label>
				<label
					>Wzorzec pierwszej grupy
					<select bind:value={pattern} onchange={clear}>
						<option value="all">Wszystkie okresy</option>
						<option value="isolated">Pojedyncze dni</option>
						<option value="run">Serie dni</option>
					</select>
				</label>
			{/if}
			<label>Od<input type="date" bind:value={from} oninput={clear} /></label>
			<label>Do<input type="date" bind:value={to} oninput={clear} /></label>
		</div>
		{#if selected?.private}
			<p>{selected.title} · Wynik — {outcomes[selected.outcome] ?? selected.outcome}</p>
			<p>Zgoda dotyczy jednego odczytu. Zmiana wyboru lub ukrycie karty usuwa wynik.</p>
			{#if selected.outcome === 'libido'}<p>
					Wymagana jest też zgoda na oceny wrażliwe w dzienniku.
				</p>{/if}
			{#if dateView}
				<label
					>Wybrana data z historii leczenia
					<input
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
			<Button disabled={busy || (dateView && !treatment)} onclick={() => load(true)}
				>Zgadzam się na to porównanie</Button
			>
			<Button onclick={() => select('all')}>Wycofaj i wróć do wszystkich</Button>
		{:else}
			<Button tone="signal" disabled={busy} onclick={() => load()}>Pokaż wyniki</Button>
		{/if}
		{#if busy}<p role="status">Odczytuję dane…</p>{/if}
		{#if error}<FormError message={error} />{/if}
	</div>
</Section>

{#if report}
	<Section title="Pokrycie obserwacji">
		<div class="space-y-2 text-sm">
			<p>
				{report.from} – {report.to} · Dni rutynowe {c.routine ?? 0} · Spontaniczne {c.spontaneous ??
					0} · Nieznane pochodzenie {c.unknown ?? 0}
			</p>
			<p>
				{report.plan.map((k) => (outcomes[k] ?? k) + ' ' + (c[k] ?? 0)).join(' · ')} · Spontaniczna senność
				{c.spontaneous_sleepiness ?? 0}
			</p>
			<p>
				Próba {c.attempted ?? 0} · Bez próby {c.no_attempt ?? 0} · Bez okazji {c.no_opportunity ??
					0} · Brak odpowiedzi o próbie {c.attempt_missing ?? 0}. Brak wpisu nie jest oceną.
			</p>
			<p>
				Dni z pomiarem · Sen {c.sleep ?? 0} · Kroki {c.steps ?? 0} · Trening {c.training ?? 0} · HRV {c.hrv ??
					0}
			</p>
			<details>
				<summary class="cursor-pointer">Zasady i ograniczenia</summary>
				<p>
					Dzień liczymy lokalnie. Bierzemy pierwszą rutynową ocenę w danym dniu. Porównujemy podobne
					typy dni i sześciogodzinne pory. Serię liczymy raz, od ostatniego dnia. Pory roku
					porównujemy raz na tydzień. Okna nie nakładają się. Punktem odniesienia jest najbliższa
					pasująca druga grupa w wybranym okresie.
				</p>
				<p>
					Sen porównujemy ze średnią z co najmniej 7 poprzednich nocy w ciągu 28 dni. Pokrycie
					pokazuje liczbę obserwowanych okien względem możliwych dni. Różnica to pierwsza grupa
					minus druga.
				</p>
				<p>Zmiany przesunięcia UTC — {report.offset_days.join(', ') || 'brak obserwacji'}</p>
				<p>
					Podróże, powroty, wolne, konflikty i zakłócenia eksperymentu — {report.context_days.join(
						', '
					) || 'brak obserwacji'}
				</p>
				<p>
					Różnice mogą wynikać z rytmu dnia, innych aktywności, braków wpisów lub przypadku. Błąd
					standardowy opisuje zmienność oszacowania i nie uwzględnia wszystkich takich czynników.
					Porównania nie ustalają przyczyny.
				</p>
			</details>
		</div>
	</Section>
	<div class="grid gap-4 lg:grid-cols-2">
		{#each report.questions as q (q.id)}<Result {q} />{/each}
	</div>
{/if}

<style>
	label {
		display: grid;
		gap: 0.35rem;
		min-width: 0;
	}
	input,
	select {
		width: 100%;
		min-width: 0;
		padding: 0.5rem;
		border: 1px solid currentColor;
		border-radius: 0.5rem;
		background: transparent;
	}
</style>

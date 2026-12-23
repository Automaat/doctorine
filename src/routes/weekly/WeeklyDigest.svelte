<script lang="ts">
	import { Button, Link, Section } from '@smykla-skalski/sui';
	import { lags, outcomes, type Comparison } from '$lib/comparisons';
	import { digestPeriods, readDigest } from './digest';

	let { account, end, today }: { account: number; end: string; today: string } = $props();
	let weeks = $state(13);
	const periods = $derived(digestPeriods(end, today, weeks));
	const valid = $derived(
		periods.previous.from >= '0002-01-01' && periods.current.to < '9999-01-01'
	);
	const pauseKey = $derived('doctorine-plan-paused-' + account);
	let paused = $state(false);
	let enabled = $state(false);
	let failed = $state(false);
	let digest = $state.raw<Awaited<ReturnType<typeof readDigest>>>();
	let request: AbortController | undefined;
	const number = new Intl.NumberFormat('pl', { maximumFractionDigits: 2 });

	function close() {
		request?.abort();
		enabled = false;
		failed = false;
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
			const result = await readDigest(account, periods, signal);
			if (!signal.aborted) digest = result;
		} catch {
			if (!signal.aborted) failed = true;
		} finally {
			if (!signal.aborted) request = undefined;
		}
	}
</script>

<svelte:document
	onvisibilitychange={() => {
		if (document.hidden) close();
	}}
/>
<svelte:window onpagehide={close} />

{#snippet coverage(c: Record<string, number>)}
	Dni rutynowe {c.routine ?? 0} · Spontaniczne {c.spontaneous ?? 0} · Nieznane pochodzenie {c.unknown ??
		0}
{/snippet}

{#snippet context(offsets: string[], count: number)}
	Zmiany przesunięcia UTC — {offsets.join(', ') || 'brak obserwacji'} · Dni z podróżą, wolnym lub innymi
	zakłóceniami {count}.
{/snippet}

{#snippet estimate(q: Comparison)}
	{#if q.readiness === 'ready' && q.difference != null && q.uncertainty != null}
		Różnica {number.format(q.difference)}
		{q.unit} · Błąd standardowy {number.format(q.uncertainty)}
		{q.unit} ·
	{/if}
	Pokrycie {q.observed_days}/{q.eligible_days} · Niezależne pary {q.independent_pairs}
{/snippet}

<Section title="Podsumowanie dziennika">
	<div class="space-y-3">
		<p>
			Wszystko · Zobacz porównania bez prywatnych pytań. Ukrycie karty zamyka podsumowanie. Odczyt
			nie zmienia zgód ani powiadomień.
			<Link href="/settings">Ustawienia przypomnień</Link>
		</p>
		<div class="flex flex-wrap items-end gap-2">
			<label class="field-label">
				<span>Pełne tygodnie</span>
				<select class="native-field min-h-11" bind:value={weeks}>
					{#each [1, 4, 13, 26, 52] as size}
						<option value={size}>{size}</option>
					{/each}
				</select>
			</label>
			{#if !enabled || failed}
				<Button disabled={!valid} onclick={openDigest}>
					{failed ? 'Spróbuj ponownie' : 'Pokaż podsumowanie'}
				</Button>
			{/if}
			{#if enabled}<Button onclick={close}>Wyłącz podsumowanie</Button>{/if}
		</div>
		{#if valid}
			<p>{periods.current.from} – {periods.current.to} · Pomijamy niepełny dzień.</p>
		{:else}
			<p>Wybierz krótszy okres lub późniejszą datę końcową.</p>
		{/if}
		{#if enabled}
			<div class="space-y-2 rounded-md bg-canvas p-3">
				<h3 class="font-semibold">Plan na dziś</h3>
				{#if paused}<p>Plan wstrzymany w tej karcie.</p>
				{:else}
					<p>
						Raz dziennie o podobnej porze oceń energię, senność i nastrój. Każdą odpowiedź możesz
						pominąć. Pozostałe obserwacje są opcjonalne.
					</p>
					<Link href="/journal">Otwórz dziennik</Link>
				{/if}
				<Button onclick={togglePlan}>{paused ? 'Wznów plan' : 'Wstrzymaj plan'}</Button>
			</div>
			{#if failed}
				<p role="alert">Nie udało się odczytać podsumowania.</p>
			{:else if digest}
				{#if digest.coverage}
					<p>{@render coverage(digest.coverage)}</p>
					<p>Wybrany okres · {@render context(digest.offsets, digest.context)}</p>
					{#if digest.previous}
						<p>
							Poprzednio · {periods.previous.from} – {periods.previous.to} · {@render coverage(
								digest.previous.coverage
							)}
						</p>
						<p>Poprzednio · {@render context(digest.previous.offsets, digest.previous.context)}</p>
					{/if}
					<p>
						Próba {digest.coverage.attempted ?? 0} · Bez próby {digest.coverage.no_attempt ?? 0}
						· Bez okazji {digest.coverage.no_opportunity ?? 0} · Brak odpowiedzi o próbie {digest
							.coverage.attempt_missing ?? 0}. Brak wpisu nie jest oceną.
					</p>
					<Link href="/journal/timeline">Sprawdź kontekst</Link>
					<p class="text-secondary">
						Różnica oznacza wynik pierwszej grupy minus wynik drugiej. Pokrycie liczy okna z
						wynikiem względem możliwych dni. Błąd standardowy opisuje niepewność oszacowania. Zmiany
						rytmu dnia, wybiórcze wpisy i przypadek mogą tłumaczyć różnice. Porównania nie ustalają
						przyczyny.
					</p>
				{/if}
				{#each digest.rows as group}
					{#if group.items.length}
						<h3 class="font-semibold">{group.title} · {group.items.length}</h3>
						{#each group.items as { q, prior } (q.id)}
							<details class="border-t border-line pt-2">
								<summary class="cursor-pointer">
									{q.title} · {@render estimate(q)}
								</summary>
								<p>
									{q.contrast} → {outcomes[q.outcome] ?? q.outcome} · {lags[q.lag]}
									{#if q.exploratory}
										· Eksploracyjne · Okno główne — {lags[q.primary_lag]}{/if}
								</p>
								{#if prior}
									<p>
										Poprzednio · {#if prior.readiness === 'insufficient'}za mało danych ·
										{/if}{@render estimate(prior)}
									</p>
								{/if}
								{#each new Set([...q.missing, q.next]) as reason}<p>{reason}</p>{/each}
								<Link href={'/journal/comparisons?question=' + encodeURIComponent(q.id)}
									>Porównanie · {q.title}</Link
								>
							</details>
						{/each}
					{/if}
				{/each}
				{#if digest.locked}
					<p>Wymaga zgody · <Link href="/journal">Sprawdź zgody w dzienniku</Link></p>
				{/if}
				<Link href="/journal/comparisons">Wszystkie pytania i zgody na pojedynczy odczyt</Link>
			{:else}
				<p role="status">Odczytuję dane…</p>
			{/if}
		{/if}
	</div>
</Section>

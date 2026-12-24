<script lang="ts">
	import { onMount } from 'svelte';
	import {
		Button,
		ConfirmDialog,
		Disclosure,
		ErrorState,
		FactList,
		FormError,
		Link,
		Section,
		Select,
		toast
	} from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { formatDate, formatDateTime, formatMinutes, formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';
	import type { Consent } from './journal';

	type Area = { id: string; token: string; first: string; last: string; supported: boolean };
	type Reading = {
		name: string;
		value: number | null;
		unit: string;
		samples: number;
		quality: string;
		reason?: string;
	};
	type State = {
		purpose: string;
		area: string;
		area_code: string;
		retired: boolean;
		no_coverage: boolean;
		settings_revision: number;
		day_revision: number;
		withdrawn: boolean;
		attempted_at: string | null;
		fetched_at: string | null;
		summary: { day: string; hours: number; readings: Reading[] } | null;
	};
	type Offer = { lost: string[]; token: string };
	type Snapshot = { replacement?: Offer; areas: Area[]; states: State[] };
	let { account, day, consents }: { account: number; day: string; consents: Consent[] } = $props();
	const names = $derived<Record<string, string>>({
		temperature_2m: tr('Temperatura', 'Temperature'),
		surface_pressure: tr('Ciśnienie', 'Pressure'),
		cloud_cover: tr('Zachmurzenie', 'Clouds'),
		sunshine_duration: tr('Słońce', 'Sunshine'),
		pm2_5: 'PM2.5',
		pm10: 'PM10',
		alder_pollen: tr('Pyłki olchy', 'Alder pollen'),
		birch_pollen: tr('Pyłki brzozy', 'Birch pollen'),
		grass_pollen: tr('Pyłki traw', 'Grass pollen'),
		mugwort_pollen: tr('Pyłki bylicy', 'Mugwort pollen'),
		olive_pollen: tr('Pyłki oliwki', 'Olive pollen'),
		ragweed_pollen: tr('Pyłki ambrozji', 'Ragweed pollen')
	});
	const path = '/api/journal/outdoors';
	let snapshot = $state<Snapshot>();
	let selection = $state<Record<string, string>>({ weather: '', air: '' });
	const panels = $derived(
		snapshot?.states.map((s) => ({
			s,
			grant: consents.find((c) => c.source === 'open_meteo' && c.purpose === s.purpose),
			area: snapshot?.areas.find((a) => a.token === selection[s.purpose]),
			title:
				s.purpose === 'weather'
					? tr('Pogoda', 'Weather')
					: tr('Powietrze i pyłki', 'Air and pollen')
		})) ?? []
	);
	let busy = $state(false);
	let failed = $state(false);
	let error = $state('');
	let asking = $state(false);
	let confirming = $state(false);
	let pending = $state<{ offer: Offer; saved: State; grant: Consent; selection: string }>();
	let removing = $state<State>();
	const idle = $derived(
		!!snapshot &&
			!snapshot.areas.length &&
			snapshot.states.every((s) => !s.summary && !s.area && !s.withdrawn && !s.attempted_at)
	);
	onMount(() => {
		void load();
	});

	async function load() {
		try {
			snapshot = await api.get<Snapshot>(path, { query: { day, account_id: account } });
			failed = false;
		} catch {
			failed = true;
			snapshot = undefined;
		}
	}
	async function update(s: State, action: string, grant?: Consent, offer?: Offer) {
		busy = true;
		error = '';
		try {
			snapshot = await api.post<Snapshot>(path, {
				account_id: account,
				day,
				purpose: s.purpose,
				action,
				selection: offer ? pending?.selection : selection[s.purpose],
				...(offer ? { confirmation: offer.token } : {}),
				grant_revision: grant?.revision,
				settings_revision: s.settings_revision,
				day_revision: s.day_revision
			});
			if (snapshot.replacement && grant && action === 'refresh') {
				pending = { offer: snapshot.replacement, saved: s, grant, selection: selection[s.purpose] };
				confirming = true;
			} else {
				pending = undefined;
				toast({ title: outcome(action, s.purpose) });
			}
			selection[s.purpose] = '';
		} catch (e) {
			error =
				e instanceof ApiError && [400, 422, 429, 502].includes(e.status)
					? e.message
					: tr(
							'Nie wiadomo, czy zmiana się zapisała. Sprawdź stan, zanim spróbujesz ponownie',
							'The change is not confirmed. Check the current state before you try again'
						);
			await load();
		} finally {
			busy = false;
		}
	}

	function outcome(action: string, purpose: string) {
		if (action === 'start') return tr('Codzienne pobieranie włączone', 'Daily refresh is on');
		if (action === 'stop') return tr('Codzienne pobieranie wyłączone', 'Daily refresh is off');
		if (action === 'withdraw') return tr('Dane z tego dnia usunięte', 'Summary removed');
		return snapshot?.states.find((row) => row.purpose === purpose)?.no_coverage
			? tr('Nie ma nowych odczytów', 'No new readings available')
			: tr('Dane z tego dnia odświeżone', 'Daily summary updated');
	}

	function reading(m: Reading, hours: number) {
		if (m.reason === 'unaligned_interval')
			return tr('brak, bo godziny przecinają północ', 'none, because the hours cross midnight');
		if (m.value === null) return null;
		const value =
			m.unit === 's'
				? formatMinutes(m.value / 60)
				: `${formatNumber(m.value, { maximumFractionDigits: 1 })} ${
						m.unit === 'grains/m³' ? tr('ziaren/m³', 'grains/m³') : m.unit
					}`;
		if (m.quality !== 'partial') return value;
		return `${value} (${m.samples}/${hours} ${tr('godz.', 'h')})`;
	}

	/** Says why a day has nothing to show, or that what it shows is older than the last attempt. */
	function standing(s: State) {
		if (s.no_coverage)
			return s.summary
				? tr(
						'Ostatnie pobieranie nie dało odczytów, więc widać poprzednie dane',
						'The last refresh had no readings, so these are the previous ones'
					)
				: tr(
						'Nie ma odczytów z tego dnia. Spróbuj ponownie za sześć godzin',
						'No readings for this day. Try again in six hours'
					);
		if (s.attempted_at && s.attempted_at !== s.fetched_at && !s.withdrawn)
			return tr(
				'Ostatnie pobieranie nie zmieniło danych. Ponowna próba po sześciu godzinach',
				'The last refresh did not change the summary. Retry after six hours'
			);
		if (s.summary) return '';
		return s.withdrawn
			? tr('Dane z tego dnia są usunięte', 'The summary for this day was removed')
			: tr('Brak danych z tego dnia', 'No summary for this day');
	}
</script>

<Section title={tr('Pogoda i powietrze', 'Weather and air')}>
	{#if failed}
		<ErrorState
			title={tr('Nie udało się wczytać danych o pogodzie', 'Weather could not load')}
			description={tr('Spróbuj ponownie za chwilę', 'Try again in a moment')}
			onretry={load}
		/>
	{:else if !snapshot}
		<p role="status" class="text-secondary">{tr('Wczytuję…', 'Loading…')}</p>
	{:else if idle}
		<p class="text-secondary">
			{tr(
				'Brak danych z tego dnia. Na tym serwerze nie ustawiono żadnego obszaru',
				'No summary for this day. This server has no area set up'
			)}
		</p>
	{:else}
		{#if error}<div class="mb-4"><FormError message={error} /></div>{/if}
		<div class="sources">
			{#each panels as { s, grant, area, title } (s.purpose)}
				{const note = $derived(standing(s))}
				<div class="source">
					<h3>{title}</h3>
					{#if s.summary}
						{const hours = $derived(s.summary.hours)}
						<FactList
							missingLabel={tr('brak danych', 'no data')}
							facts={s.summary.readings.map((m) => ({
								label: names[m.name] ?? m.name,
								value: reading(m, hours)
							}))}
						/>
					{/if}
					{#if note}<p class="text-sm text-secondary">{note}</p>{/if}
					<Disclosure
						summary={tr('Pobieranie danych', 'Data refresh')}
						hint={s.area ? `${tr('codziennie', 'daily')} · ${s.area}` : tr('wyłączone', 'off')}
					>
						<div class="grid gap-4">
							{#if !grant?.granted}
								<p class="text-sm">
									{tr('Najpierw włącz to źródło.', 'Turn this source on first.')}
									<Link href="/settings/privacy">{tr('Otwórz zgody', 'Open consents')}</Link>
								</p>
							{:else if snapshot.areas.length}
								<label class="field-label"
									><span>{tr('Obszar', 'Area')} · {title}</span>
									<Select
										disabled={busy}
										bind:value={selection[s.purpose]}
										options={[
											{ value: '', label: tr('Wybierz obszar', 'Choose an area') },
											...snapshot.areas.map((a) => ({ value: a.token, label: a.id }))
										]}
									/>
								</label>
								{#if area}
									{#if !area.supported}
										<p class="text-sm">
											{tr(
												'Ta data nie istnieje w wybranym obszarze',
												'This date does not exist in the chosen area'
											)}
										</p>
									{:else if day < area.first || day > area.last}
										<p class="text-sm">
											{tr('Pobrać można dni od', 'You can refresh days from')}
											{formatDate(area.first)}
											{tr('do', 'to')}
											{formatDate(area.last)}
										</p>
									{/if}
									<div class="flex flex-wrap gap-2">
										<Button
											disabled={busy || !area.supported || day < area.first || day > area.last}
											onclick={() => update(s, 'refresh', grant)}
											>{tr('Pobierz ten dzień', 'Refresh this day')}</Button
										>
										{#if area.id !== s.area}
											<Button
												disabled={busy || !area.supported}
												onclick={() => update(s, 'start', grant)}
												>{tr('Pobieraj codziennie', 'Refresh daily')}</Button
											>
										{/if}
									</div>
								{/if}
								<p class="text-sm text-secondary">
									{tr(
										'Open-Meteo dostaje tylko przybliżony obszar i daty. Codzienne pobieranie zapisuje kod obszaru i sprawdza wczorajszy dzień.',
										'Open-Meteo gets only a coarse area and dates. Daily refresh saves the area code and checks yesterday.'
									)}
								</p>
							{:else}
								<p class="text-sm">
									{tr(
										'Na tym serwerze nie ustawiono żadnego obszaru',
										'This server has no area set up'
									)}
								</p>
							{/if}
							{#if s.summary}
								<FactList
									facts={[
										{
											label: tr('Obszar tych danych', 'Area of this summary'),
											value:
												s.area_code +
												(s.retired ? ` (${tr('poprzednia definicja', 'previous definition')})` : '')
										},
										{ label: tr('Pobrano', 'Retrieved'), value: formatDateTime(s.fetched_at) }
									]}
								/>
							{/if}
							{#if s.area || s.summary}
								<div class="flex flex-wrap gap-2">
									{#if s.area}
										<Button disabled={busy} onclick={() => update(s, 'stop')}
											>{tr('Wyłącz codzienne pobieranie', 'Stop daily refresh')}</Button
										>
									{/if}
									{#if s.summary}
										<Button
											tone="stop-quiet"
											disabled={busy}
											onclick={() => {
												removing = s;
												asking = true;
											}}>{tr('Usuń dane z tego dnia', 'Remove this summary')}</Button
										>
									{/if}
								</div>
							{/if}
						</div>
					</Disclosure>
				</div>
			{/each}
		</div>
		<p class="mt-3 text-sm text-secondary">
			{tr(
				'Szacunki modeli Open-Meteo i CAMS dla okolicy: średnie z godzin, a słońce jako suma',
				'Open-Meteo and CAMS model estimates for the area: hourly means, with sunshine as a total'
			)}
		</p>
	{/if}
</Section>

<ConfirmDialog
	bind:open={confirming}
	oncancel={() => {
		pending = undefined;
		if (snapshot) delete snapshot.replacement;
	}}
	title={tr('Zastąpić zapisane podsumowanie?', 'Replace the saved summary?')}
	consequence={tr('Znikną następujące dane', 'These readings will be lost') +
		' · ' +
		(pending?.offer.lost.map((k) => names[k] ?? k).join(', ') ?? '') +
		'. ' +
		tr('Tej zmiany nie można cofnąć.', 'This cannot be undone.')}
	confirmLabel={tr('Zastąp podsumowanie', 'Replace summary')}
	tone="stop"
	onconfirm={async () => {
		if (pending) await update(pending.saved, 'confirm', pending.grant, pending.offer);
	}}
/>

<ConfirmDialog
	bind:open={asking}
	title={tr('Usunąć dane z tego dnia?', 'Remove this summary?')}
	consequence={tr(
		'Codzienne pobieranie z tego źródła też się zatrzyma',
		'Daily refresh for this source stops as well'
	)}
	confirmLabel={tr('Usuń dane', 'Remove summary')}
	tone="stop"
	onconfirm={async () => {
		if (removing) await update(removing, 'withdraw');
	}}
/>

<style>
	.sources {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
		gap: var(--sui-space-5) var(--sui-space-8);
	}
	.source {
		display: grid;
		align-content: start;
		gap: var(--sui-space-3);
	}
	h3 {
		font-weight: 600;
	}
</style>

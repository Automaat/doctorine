<script lang="ts">
	import { getAbortSignal } from 'svelte';
	import {
		Button,
		Disclosure,
		FactList,
		FormError,
		Link,
		Section,
		toast
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { enabledScopes } from '$lib/deviceSync';
	import { formatDate, formatDelta, formatNumber } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { measureText } from '$lib/metrics';
	import FormModal from '$lib/ui/FormModal.svelte';
	import type { Consent } from './journal';
	import { nutrients, previewServings, replacement, type Preview, type Saved } from './nutrition';

	let { day, account, consents }: { day: string; account: number; consents: Consent[] } = $props();
	const consent = $derived(
		consents.find((c) => c.source === 'device' && c.purpose === 'nutrition')
	);
	const grant = $derived(consent?.granted && consent.revision > 0 ? consent.revision : undefined);
	const path = '/api/sync/aggregates';
	let saved = $state<Saved>();
	let preview = $state<Preview>();
	let confirming = $state(false);
	let busy = $state(false);
	let loaded = $state(false);
	let error = $state('');
	let nextPosition = $state<number>();
	const proposed = $derived(preview && replacement(preview, saved));
	const scope = $derived.by(() => ({
		account,
		day,
		grant,
		revision: consent?.revision,
		signal: getAbortSignal()
	}));

	function clear() {
		confirming = false;
		error = '';
		nextPosition = undefined;
		preview = undefined;
	}

	function resetDay() {
		clear();
		saved = undefined;
		loaded = false;
	}

	$effect(() => {
		void scope;
		resetDay();
		busy = false;
	});

	async function load() {
		if (busy) return;
		const current = scope;
		resetDay();
		busy = true;
		try {
			if (!Number.isSafeInteger(current.account) || current.account < 1) {
				throw new Error('Invalid account');
			}
			const rows = await api.get<Saved[]>(path, {
				query: {
					account_id: current.account,
					family: 'nutrition',
					from: current.day,
					to: current.day
				},
				signal: current.signal
			});
			if (current.signal.aborted) return;
			if (
				!Array.isArray(rows) ||
				rows.length > 1 ||
				rows.some((r) => r.day !== current.day || r.family !== 'nutrition')
			) {
				throw new Error('Unexpected dietary totals');
			}
			saved = rows[0];
			loaded = true;
		} catch {
			if (current.signal.aborted) return;
			resetDay();
			error = tr(
				'Nie udało się wczytać danych o diecie. Sprawdź konto i spróbuj ponownie.',
				'Dietary totals unavailable. Check your account and try again.'
			);
		} finally {
			if (!current.signal.aborted) busy = false;
		}
	}

	async function select(input: HTMLInputElement) {
		const current = scope;
		const file = input.files?.[0];
		input.value = '';
		clear();
		if (!file || !current.grant || busy) return;
		busy = true;
		try {
			if (file.size > 2 * 1024 * 1024) throw new Error('Too large');
			const text = await file.text();
			if (!current.signal.aborted) preview = previewServings(text, current.day);
		} catch {
			if (!current.signal.aborted)
				error = tr(
					'Nie można odczytać pliku. Wybierz plik CSV Servings do 2 MiB.',
					'Cannot read this file. Choose a Servings CSV up to 2 MiB.'
				);
		} finally {
			if (!current.signal.aborted) busy = false;
		}
	}

	async function sync(form: FormData) {
		if (busy || !grant || !proposed || location.protocol !== 'https:') return;
		const key = form.get('deviceKey');
		const raw = form.get('position');
		const position = Number(raw);
		if (typeof key !== 'string' || !/^dsync_[A-Za-z0-9_-]{43}$/.test(key)) {
			throw new Error(tr('Sprawdź klucz urządzenia', 'Check the device key'));
		}
		if (
			raw !== String(position) ||
			!Number.isSafeInteger(position) ||
			position < 0 ||
			position >= Number.MAX_SAFE_INTEGER
		) {
			throw new Error(tr('Podaj pozycję urządzenia', 'Enter the device position'));
		}
		const aggregate = proposed;
		const current = scope;
		busy = true;
		error = '';
		try {
			const user = await api.get<{ id: number }>('/api/auth/me', { signal: current.signal });
			if (current.signal.aborted) return;
			if (user.id !== current.account) throw new Error('Account changed');
			const grants = await api.get<Consent[]>('/api/consents', { signal: current.signal });
			if (current.signal.aborted) return;
			if (enabledScopes(grants).nutrition !== current.grant) {
				throw new Error('Access changed');
			}
			const response = await fetch('/api/sync/v1', {
				method: 'POST',
				credentials: 'omit',
				redirect: 'error',
				signal: current.signal,
				headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key },
				body: JSON.stringify({
					account_id: current.account,
					cursor: position,
					aggregates: [aggregate]
				})
			});
			if (current.signal.aborted) return;
			if (response.status === 401 || response.status === 403) {
				resetDay();
				error = tr(
					'Brak dostępu. Sprawdź zgodę i połączenie urządzenia. Wczytaj dzień ponownie.',
					'Access denied. Check consent and device access, then load the day again.'
				);
				return;
			}
			if (response.status !== 200 || (await response.json()).cursor !== position + 1)
				throw new Error('Unconfirmed');
			if (current.signal.aborted) return;
			clear();
			saved = aggregate;
			nextPosition = position + 1;
			toast({ title: tr('Zapisano dane o diecie', 'Dietary totals saved') });
		} catch {
			if (current.signal.aborted) return;
			resetDay();
			error = tr(
				'Nie wiadomo, czy dane się zapisały. Sprawdź zapisany dzień i pozycję urządzenia. Zachowaj osobno plik pierwotny i poprawiony.',
				'Import unconfirmed. Check the saved day and device position. Keep the original and corrected files separate.'
			);
		} finally {
			if (!current.signal.aborted) busy = false;
		}
	}

	const labels = $derived({
		energy_kcal: tr('Energia', 'Energy'),
		protein_mg: tr('Białko', 'Protein'),
		iron_ug: tr('Żelazo', 'Iron'),
		calcium_mg: tr('Wapń', 'Calcium'),
		vitamin_d_ug: tr('Witamina D', 'Vitamin D')
	});

	function unavailable(reason?: string) {
		const messages: Record<string, string> = {
			'Unsupported unit': tr('Nieobsługiwana jednostka', 'Unsupported unit'),
			'Missing column': tr('Brak kolumny', 'Missing column'),
			'Missing serving value': tr('Brak wartości dla porcji', 'Missing serving value'),
			'Invalid quantity': tr('Nieprawidłowa ilość', 'Invalid quantity'),
			'Below rounding threshold': tr('Poniżej progu zaokrąglenia', 'Below rounding threshold'),
			'Outside sync range': tr('Poza zakresem zapisu', 'Outside the supported range'),
			'No dietary servings': tr('Brak porcji żywności', 'No food servings')
		};
		return messages[reason ?? ''] ?? tr('Brak danych', 'No data');
	}

	function facts(values: Preview['values'], missing?: Preview['missing']) {
		return nutrients.map(({ key, unit }) => {
			const value = values[key];
			return {
				label: labels[key],
				value: value === undefined ? unavailable(missing?.[key]) : measureText(value, unit)
			};
		});
	}

	const recorded = $derived(saved && 'values' in saved ? saved : undefined);
	const offset = (minutes: number) =>
		`${tr('Różnica względem UTC', 'UTC offset')} ${formatDelta(minutes)} min`;
</script>

<Section title={tr('Dieta', 'Diet')} description={formatDate(day)}>
	<div class="grid min-w-0 gap-4 text-sm wrap-anywhere">
		{#if error}<FormError message={error} />{/if}
		{#if !grant}
			<p class="text-secondary">
				{tr(
					'Zgoda jest wyłączona. Możesz przeglądać zapisane dane.',
					'Consent is off. You can still review saved totals.'
				)}
				<Link href="/settings/privacy">{tr('Zgody', 'Consents')}</Link>
			</p>
		{/if}
		{#if !loaded}
			<div>
				<Button loading={busy} onclick={load}>
					{tr('Pokaż dane o diecie', 'Show dietary totals')}
				</Button>
			</div>
		{:else if saved && 'withdrawn' in saved}
			<p>
				{tr(
					'Dane wycofano. Nie można ponownie zapisać tego dnia.',
					'Totals withdrawn. This day is closed to imports.'
				)}
			</p>
		{:else}
			{#if recorded}
				<p class="font-medium">
					{recorded.coverage === 'partial'
						? tr('Zapisano tylko część dnia', 'Only part of the day was recorded')
						: tr('Zapisano cały dzień', 'The full day was recorded')}
				</p>
				<FactList layout="rows" facts={facts(recorded.values)} />
				{#if nextPosition !== undefined}
					<p role="status">
						{tr('Następna pozycja urządzenia', 'Next device position')}
						{formatNumber(nextPosition, { useGrouping: false })}
					</p>
				{/if}
				<Disclosure summary={tr('Źródło danych', 'Data source')}>
					<p>
						{tr('Połączone urządzenie', 'Connected device')} · {offset(recorded.offset_minutes)}
						· {tr('Wersja', 'Version')}
						{formatNumber(recorded.revision)}
					</p>
				</Disclosure>
			{:else if !preview}
				<p class="text-secondary">
					{tr('Brak danych o diecie z tego dnia.', 'No dietary totals saved.')}
				</p>
			{/if}
			{#if grant}
				<p class="max-w-prose">
					{tr(
						'Wybierz plik Servings CSV z aplikacji Cronometer. Podgląd powstaje na tym urządzeniu. Sprawdź, czy strefa czasowa zgadza się z dziennikiem. Pomijamy suplementy i nieznane kategorie.',
						'Choose a Cronometer Servings CSV. The preview stays on this device. Check that the time zone matches the diary. Supplements and unknown categories are excluded.'
					)}
				</p>
				<Disclosure summary={tr('Jednostki i zaokrąglanie', 'Units and rounding')}>
					<div class="grid max-w-prose gap-2">
						<p>
							{tr(
								'Plik uwzględnia wielkość porcji. Sumujemy kcal i mg wapnia. Gramy białka przeliczamy na mg, a mg żelaza na µg. Liczbę IU witaminy D dzielimy przez 40, aby uzyskać µg.',
								'Servings include portion size. We sum kcal and calcium in mg, convert protein from g to mg and iron from mg to µg, and divide vitamin D in IU by 40 to get µg.'
							)}
						</p>
						<p>
							{tr(
								'Zaokrąglamy sumę dnia, połówki w górę. Pomijamy braki, nieobsługiwane jednostki i dodatnie sumy poniżej połowy jednostki. Zapisane zero pozostaje zerem.',
								'We round daily totals once, halves up. Missing values, unsupported units and positive totals below half a unit are omitted. An observed zero stays zero.'
							)}
						</p>
						<p>
							{tr(
								'Wpisy o posiłkach pozostają osobno. Dawki znajdziesz tutaj.',
								'Meal entries stay separate. Find doses here.'
							)}
							<Link href="/supplements">{tr('Suplementy', 'Supplements')}</Link>
						</p>
					</div>
				</Disclosure>
				<label class="field-label min-w-0">
					<span>{tr('Podgląd porcji', 'Preview servings')} · {formatDate(day)}</span>
					<input
						type="file"
						accept=".csv,text/csv"
						class="native-field w-full min-w-0"
						disabled={busy}
						onchange={(e) => select(e.currentTarget)}
					/>
				</label>
				{#if preview}
					<h3 class="font-semibold">{tr('Podgląd', 'Preview')} · Cronometer</h3>
					<p role="status">
						{tr('Niepełny dzień', 'Partial day')} · {offset(preview.offset)} ·
						{count(
							preview.count,
							['porcja żywności', 'porcje żywności', 'porcji żywności'],
							['food serving', 'food servings']
						)}
					</p>
					<p>
						{tr('Pominięto', 'Excluded')}
						{count(
							preview.supplements,
							['suplement', 'suplementy', 'suplementów'],
							['supplement', 'supplements']
						)}
						{tr('oraz', 'and')}
						{count(
							preview.excluded,
							[
								'wpis o nieznanej kategorii',
								'wpisy o nieznanej kategorii',
								'wpisów o nieznanej kategorii'
							],
							['uncategorised entry', 'uncategorised entries']
						)}
					</p>
					<FactList layout="rows" facts={facts(preview.values, preview.missing)} />
					{#if proposed && location.protocol !== 'https:'}
						<p>
							{tr(
								'Otwórz Doctorine przez HTTPS, aby zapisać dane.',
								'Open Doctorine over HTTPS to save totals.'
							)}
						</p>
					{:else if proposed}
						<p class="max-w-prose">
							{tr(
								'Wyślesz tylko sumy z tego dnia i dane potrzebne do synchronizacji.',
								'Only this day’s totals and sync details will be sent.'
							)}
							{#if recorded}
								{tr(
									'Zastąpienie dnia usuwa wartości, których brakuje w podglądzie. Użyj tego samego urządzenia.',
									'Replacing the day removes fields missing in the preview. Use the original device.'
								)}
							{/if}
						</p>
						<Link href="/settings/connections/devices"
							>{tr('Sprawdź pozycję urządzenia', 'Check the device position')}</Link
						>
					{:else}
						<p>
							{preview.available
								? tr('Te dane są już zapisane.', 'Already saved. No changes.')
								: tr('Brak wartości do zapisania.', 'No available totals for this day.')}
						</p>
					{/if}
					<div class="flex flex-wrap gap-2">
						{#if proposed && location.protocol === 'https:'}
							<Button disabled={busy} tone="signal" onclick={() => (confirming = true)}>
								{tr('Przejdź do zapisu', 'Review import')}
							</Button>
						{/if}
						<Button disabled={busy} onclick={clear}>{tr('Wyczyść podgląd', 'Clear preview')}</Button
						>
					</div>
				{/if}
			{/if}
		{/if}
	</div>
</Section>

{#if proposed && grant}
	<FormModal
		bind:open={confirming}
		title={tr('Dieta', 'Diet') + ' · ' + formatDate(day)}
		description={tr(
			'Użyj klucza urządzenia połączonego tylko z dietą.',
			'Use the key for a device connected only for diet.'
		)}
		submitLabel={recorded
			? tr('Zastąp dane o diecie', 'Replace dietary totals')
			: tr('Zapisz dane o diecie', 'Save dietary totals')}
		save={sync}
	>
		{#if recorded}
			<p>
				{tr(
					'Zapis usunie z tego dnia wartości, których nie ma w podglądzie.',
					'Saving removes any values missing from the preview for this day.'
				)}
			</p>
		{/if}
		<label class="field-label">
			<span>{tr('Klucz urządzenia', 'Device key')}</span>
			<input class="native-field" name="deviceKey" type="password" autocomplete="off" required />
		</label>
		<label class="field-label">
			<span>{tr('Pozycja urządzenia', 'Device position')}</span>
			<input class="native-field" name="position" type="number" min="0" step="1" required />
		</label>
	</FormModal>
{/if}

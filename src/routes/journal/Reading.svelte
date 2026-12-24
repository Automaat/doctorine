<script lang="ts">
	import { parseDate } from '@internationalized/date';
	import { Button, Disclosure, ErrorState, FactList, Section } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { formatDate, formatMinutes, formatNumber, formatRange } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import type { Consent } from './journal';

	type Total = {
		family: 'reading';
		day: string;
		revision: number;
		coverage?: 'complete' | 'partial';
		withdrawn?: boolean;
		values?: { reading_seconds?: number; sessions?: number };
	};

	let { day, account, consents }: { day: string; account: number; consents: Consent[] } = $props();
	let totals = $state<Total[]>();
	let error = $state<'account' | 'unavailable'>();
	let busy = $state(false);
	let controller: AbortController | undefined;

	const reading = $derived(
		consents.find((c) => c.source === 'device' && c.purpose === 'reading' && c.revision > 0)
	);
	const scope = $derived(
		reading && day && Number.isSafeInteger(account) && account > 0
			? `${account}:${day}:${reading.revision}:${reading.granted}`
			: ''
	);
	const start = $derived(
		day < '0001-01-07' ? parseDate('0001-01-01') : parseDate(day).subtract({ days: 6 })
	);
	const days = $derived(parseDate(day).compare(start) + 1);
	const current = $derived(totals?.find((row) => row.day === day));
	const observed = $derived(
		totals?.filter((row) => !row.withdrawn && row.values?.reading_seconds !== undefined) ?? []
	);
	const active = $derived(observed.filter((row) => (row.values?.reading_seconds ?? 0) > 0).length);
	const partial = $derived(observed.filter((row) => row.coverage === 'partial').length);

	$effect.pre(() => {
		void scope;
		totals = undefined;
		error = undefined;
		busy = false;
		return () => controller?.abort();
	});

	async function load() {
		if (!scope || busy) return;
		const selected = scope;
		const query = { family: 'reading', from: start.toString(), to: day, account_id: account };
		controller?.abort();
		controller = new AbortController();
		const { signal } = controller;
		const currentRequest = () => !signal.aborted && selected === scope;
		busy = true;
		totals = undefined;
		try {
			const rows = await api.get<Total[]>('/api/sync/aggregates', { query, signal });
			if (!currentRequest()) return;
			if (
				!Array.isArray(rows) ||
				!rows.every(
					(row) => row?.family === 'reading' && row.day >= query.from && row.day <= query.to
				)
			)
				throw new Error('Invalid reading history');
			totals = rows;
			error = undefined;
		} catch (cause) {
			if (!currentRequest()) return;
			error = cause instanceof ApiError && cause.status === 409 ? 'account' : 'unavailable';
		} finally {
			if (currentRequest()) busy = false;
		}
	}

	function duration(seconds?: number) {
		if (seconds === undefined) return undefined;
		const rest = `${formatNumber(seconds % 60)} s`;
		if (seconds < 60) return rest;
		const minutes = formatMinutes(Math.floor(seconds / 60));
		return seconds % 60 ? `${minutes} ${rest}` : minutes;
	}

	function dayCount(n: number) {
		return count(n, ['dzień', 'dni', 'dni'], ['day', 'days']);
	}
</script>

{#if scope}
	<Section
		title={tr('Czytanie', 'Reading')}
		description={reading?.granted
			? undefined
			: tr(
					'Zgoda jest wyłączona, historia zostaje',
					'Reading access is off. Saved history remains available.'
				)}
	>
		{#if error === 'account'}
			<ErrorState
				title={tr('Konto się zmieniło', 'Account changed')}
				description={tr(
					'Otwórz dziennik ponownie, żeby sprawdzić dane.',
					'Reopen the journal to check your totals.'
				)}
			/>
		{:else if error}
			<ErrorState
				title={tr('Nie udało się wczytać czasu czytania', 'Reading history unavailable')}
				description={tr('Spróbuj ponownie za chwilę.', 'Try again in a moment.')}
				onretry={load}
				retryLabel={tr('Spróbuj ponownie', 'Try again')}
				retryingLabel={tr('Wczytuję…', 'Loading…')}
				{busy}
			/>
		{:else if !totals}
			<Button loading={busy} onclick={load}>{tr('Pokaż czas czytania', 'Show reading time')}</Button
			>
		{:else}
			<div class="grid min-w-0 gap-3">
				{#if current?.withdrawn}
					<p class="text-secondary">
						{tr('Dane z tego dnia są wycofane', 'Reading totals for this day are withdrawn')}
					</p>
				{:else if current?.values}
					<FactList
						missingLabel={tr('brak danych', 'no data')}
						facts={[
							{
								label: tr('Czas czytania', 'Reading time'),
								value: duration(current.values.reading_seconds)
							},
							{
								label: tr('Sesje', 'Sessions'),
								value:
									current.values.sessions === undefined
										? undefined
										: formatNumber(current.values.sessions)
							}
						]}
					/>
					{#if current.coverage === 'partial'}
						<p class="text-sm text-secondary">
							{tr('Zapisano tylko część dnia', 'Only part of the day was recorded')}
						</p>
					{/if}
				{:else}
					<p class="text-secondary">
						{tr('Brak zapisu czytania z tego dnia', 'No reading record for this day.')}
					</p>
				{/if}
				{#if observed.length}
					<p class="text-sm">
						{formatRange(start.toString(), day)} ·
						{tr('Dni z odnotowanym czytaniem', 'Days with timed reading')} ·
						{formatNumber(active)}
						{tr('z', 'of')}
						{formatNumber(days)}
					</p>
					{#if observed.length < days}
						<p class="text-sm text-secondary">
							{tr('Bez pomiaru czasu', 'Without recorded duration')} · {dayCount(
								days - observed.length
							)}
						</p>
					{/if}
				{:else}
					<p class="text-sm text-secondary">
						{formatRange(start.toString(), day)} · {tr(
							'Brak pomiarów czasu czytania',
							'No reading time recorded'
						)}
					</p>
				{/if}
				<Disclosure summary={tr('Źródło i szczegóły', 'Source and details')}>
					<div class="grid max-w-prose gap-2 text-sm text-secondary">
						<p>
							{tr('Połączone urządzenie', 'Paired device')} · {formatDate(day)}
							{#if current}
								· {tr('Wersja', 'Version')} {formatNumber(current.revision)}{/if}
						</p>
						{#if current?.coverage === 'complete'}
							<p>{tr('Zapisano cały dzień', 'The full day was recorded')}</p>
						{/if}
						<p>{tr('Niepełny pomiar czasu', 'Partial time records')} · {dayCount(partial)}</p>
						<p>
							{tr(
								'Liczą się dni z czasem czytania większym od zera. Brak pomiaru nie oznacza zera.',
								'A reading day has a positive recorded duration. Missing time stays unknown.'
							)}
						</p>
					</div>
				</Disclosure>
			</div>
		{/if}
	</Section>
{/if}

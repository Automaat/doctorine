<script lang="ts">
	import {
		Button,
		ConfirmDialog,
		Disclosure,
		FactList,
		FormError,
		Link,
		Section
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { clientStatus, type Client } from '$lib/deviceSync';
	import { formatDate, formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';

	type Total = {
		family: string;
		day: string;
		revision: number;
		coverage?: 'partial' | 'complete';
		values?: { movies?: number; watching_seconds?: number };
		withdrawn?: boolean;
	};
	const path = '/api/sync/aggregates';
	let { account, day }: { account: number; day: string } = $props();
	let total = $state<Total | null>();
	let clients = $state<Client[]>();
	let checkedAt = $state(0);
	let error = $state('');
	let busy = $state(false);
	let confirming = $state(false);
	let selection: { account: number; day: string };

	$effect(() => {
		selection = { account, day };
		total = undefined;
		clients = undefined;
		error = '';
		busy = confirming = false;
	});

	async function checkPairing() {
		if (busy) return;
		const current = selection;
		busy = true;
		error = '';
		total = undefined;
		clients = undefined;
		confirming = false;
		try {
			const rows = await api.get<Client[]>('/api/sync/clients');
			if (current !== selection) return;
			checkedAt = Date.now();
			clients = rows.filter(
				(client) =>
					client.account_id === current.account &&
					Object.keys(client.scopes).length === 1 &&
					client.scopes.movies > 0
			);
		} catch {
			if (current === selection)
				error = tr(
					'Nie udało się sprawdzić urządzeń. Otwórz Połączenia w ustawieniach.',
					'Movie device details unavailable. Check Connections in Settings.'
				);
		} finally {
			if (current === selection) busy = false;
		}
	}

	async function update(withdraw = false) {
		if (busy || !day || (withdraw && (!total || total.withdrawn))) return;
		const current = selection;
		const previous = total;
		busy = true;
		confirming = false;
		clients = undefined;
		total = undefined;
		error = '';
		try {
			if (withdraw && previous) {
				await api.post(path, {
					account_id: current.account,
					aggregate: {
						family: 'movies',
						day: current.day,
						revision: previous.revision + 1,
						withdrawn: true
					}
				});
				if (current !== selection) return;
			}
			const rows = await api.get<Total[]>(path, {
				query: { family: 'movies', from: current.day, to: current.day, account_id: current.account }
			});
			if (current === selection) {
				total = rows.find((row) => row.family === 'movies' && row.day === current.day) ?? null;
			}
		} catch {
			if (current === selection)
				error = withdraw
					? tr(
							'Nie wiadomo, czy dane zostały wycofane. Wczytaj ten dzień ponownie.',
							'Withdrawal unconfirmed. Refresh movie totals before trying again.'
						)
					: tr(
							'Nie udało się wczytać danych o filmach. Odśwież stronę i spróbuj ponownie.',
							'Movie totals unavailable. Reload the page and try again.'
						);
		} finally {
			if (current === selection) busy = false;
		}
	}

	function duration(seconds: number | undefined) {
		if (seconds === undefined) return null;
		return `${formatNumber(Math.floor(seconds / 60))} min ${formatNumber(seconds % 60)} s`;
	}

	function status(client: Client) {
		switch (clientStatus(client, checkedAt)) {
			case 'paired':
				return tr('Połączone', 'Connected');
			case 'expired':
				return tr('Klucz wygasł', 'Key expired');
			case 'revoked':
				return tr('Odłączone', 'Disconnected');
		}
	}
</script>

<Section title={tr('Filmy z Jellyfin', 'Jellyfin films')}>
	<div class="grid min-w-0 gap-3">
		{#if error}
			<FormError message={error} />
		{:else if busy}
			<p role="status">{tr('Sprawdzam…', 'Checking…')}</p>
		{:else if total === null}
			<p role="status">
				{tr('Brak danych o filmach z tego dnia', 'No movie totals recorded for this day')}
			</p>
		{:else if total?.withdrawn}
			<p role="status">
				{tr('Dane o filmach z tego dnia zostały wycofane', 'Movie totals withdrawn for this day')}
			</p>
		{:else if total}
			<FactList
				missingLabel={tr('brak danych', 'Unavailable')}
				facts={[
					{
						label: tr('Zaobserwowane odtworzenia', 'Observed playbacks'),
						value: total.values?.movies === undefined ? null : formatNumber(total.values.movies)
					},
					{
						label: tr('Czas oglądania', 'Watching time'),
						value: duration(total.values?.watching_seconds)
					},
					{
						label: tr('Zapis dnia', 'Coverage'),
						value:
							total.values?.movies === undefined && total.coverage === 'complete'
								? tr('Pełny', 'Complete')
								: tr('Częściowy', 'Partial')
					}
				]}
			/>
			<p class="text-sm text-secondary">
				{tr(
					'Po ponownym uruchomieniu programu ten sam film może zostać policzony drugi raz. Czas oglądania pomija pauzy i przerwy w zapisie.',
					'Restarting the client can count the same film again. Watching time excludes pauses and gaps in recording.'
				)}
			</p>
		{/if}
		<div class="flex flex-wrap gap-2">
			<Button disabled={!day || busy} onclick={() => update()}
				>{tr('Odśwież dane o filmach', 'Refresh movie totals')}</Button
			>
			{#if total && !total.withdrawn}
				<Button tone="ghost" onclick={() => (confirming = true)}
					>{tr('Wycofaj dane o filmach', 'Withdraw movie totals')}</Button
				>
			{/if}
		</div>
		<Disclosure summary={tr('Połączenie z Jellyfin', 'Jellyfin connection')}>
			<div class="grid justify-items-start gap-2 text-sm wrap-anywhere">
				<p>
					{tr(
						'Program liczy każdy film raz dziennie podczas jednego uruchomienia.',
						'The client counts each film once per day during each run.'
					)}
				</p>
				<Link href="/settings/connections"
					>{tr('Połącz lub odłącz urządzenie', 'Connect or disconnect a device')}</Link
				>
				<Button disabled={busy} onclick={checkPairing}
					>{tr('Sprawdź połączenie', 'Check movie pairing')}</Button
				>
				{#if clients}
					{#each clients as client (client.id)}
						<p>
							{tr('Konto', 'Account')}
							{formatNumber(account)} · {tr('Urządzenie nr', 'Device no.')}
							{formatNumber(client.id)} · {status(client)} · {tr('Wersja zgody', 'Consent version')}
							{formatNumber(client.scopes.movies)} · {tr('Pozycja', 'Position')}
							{formatNumber(client.cursor)}
						</p>
					{:else}
						<p>
							{tr(
								'Brak osobnego urządzenia do filmów. Połącz urządzenie tylko do tego celu.',
								'No movies-only device. Connect a separate device for Jellyfin films.'
							)}
						</p>
					{/each}
				{/if}
			</div>
		</Disclosure>
	</div>
</Section>

<ConfirmDialog
	bind:open={confirming}
	title={tr('Wycofać dane o filmach?', 'Withdraw movie totals?')}
	consequence={`${formatDate(day)}. ${tr('Tej zmiany nie można cofnąć. Urządzenie nie prześle danych z tego dnia ponownie.', 'This cannot be undone. The device cannot send this day again.')}`}
	confirmLabel={tr('Potwierdź wycofanie', 'Confirm withdrawal')}
	tone="stop"
	onconfirm={() => update(true)}
/>

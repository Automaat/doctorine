<script module lang="ts">
	export type Status = {
		available: boolean;
		connected: boolean;
		denied: boolean;
		incomplete: number;
		retry_at: string | null;
		last_update: number;
		more: boolean;
	};
</script>

<script lang="ts">
	import {
		Button,
		Callout,
		ConfirmDialog,
		EmptyState,
		FormError,
		Section,
		Skeleton,
		toast
	} from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { count, tr } from '$lib/i18n';
	import { recentTime } from '$lib/recent';

	const path = '/api/withings';
	let settings = $state<Status>();
	let busy = $state(false);
	let confirmRemoval = $state(false);
	let error = $state('');
	let notice = $state('');

	const standing = $derived.by(() => {
		if (!settings) return '';
		if (settings.more)
			return tr(
				'Część pomiarów jest już zapisana. Kontynuuj, aby wczytać resztę.',
				'Progress saved. Continue to import the rest of your readings.'
			);
		if (settings.last_update)
			return `${tr('Ostatnia synchronizacja', 'Last sync')} ${recentTime(new Date(settings.last_update * 1000).toISOString())}`;
		return tr(
			'Połączone. Synchronizuj, aby wczytać historię ciśnienia.',
			'Connected. Sync to import your blood pressure history.'
		);
	});

	async function refresh() {
		settings = await api.get<Status>(path);
	}

	onMount(() => {
		if (new URLSearchParams(window.location.search).get('withings') === 'failed') {
			error = tr(
				'Połączenie z Withings się nie udało. Spróbuj ponownie.',
				'Withings authorization failed. Try connecting again.'
			);
		}
		refresh().catch(
			() =>
				(error = tr('Nie udało się wczytać ustawień Withings.', 'Cannot load Withings settings.'))
		);
	});

	async function change(action: 'connect' | 'sync' | 'remove') {
		busy = true;
		error = notice = '';
		try {
			if (action === 'connect') {
				const { url } = await api.post<{ url: string }>(path + '/connect');
				window.location.assign(url);
				return;
			}
			if (action === 'sync') {
				await api.post(path + '/sync');
			} else {
				const { revoked } = await api.del<{ revoked: boolean }>(path);
				notice = revoked
					? tr(
							'Withings odłączony, a wczytane z niego pomiary usunięte.',
							'Withings disconnected and imported readings removed.'
						)
					: tr(
							'Pomiary i klucze usunięte z Doctorine. Odbierz też dostęp Doctorine w aplikacji Withings.',
							'Readings and keys removed from Doctorine. Revoke Doctorine access in Withings too.'
						);
			}
		} catch {
			error =
				action === 'sync'
					? tr(
							'Synchronizacja się nie udała. Sprawdź połączenie i spróbuj ponownie.',
							'Sync failed. Check the connection and retry.'
						)
					: tr(
							'Nie udało się potwierdzić zmiany. Sprawdź połączenie.',
							'Cannot confirm the change. Check your connection.'
						);
		} finally {
			await refresh().catch(
				() =>
					(error = tr(
						'Odśwież stronę, aby sprawdzić połączenie z Withings.',
						'Reload to check the Withings connection.'
					))
			);
			if (action === 'sync' && !error && !settings?.more)
				toast({ title: tr('Pomiary z Withings są aktualne', 'Withings sync complete') });
			busy = false;
		}
	}
</script>

{#if settings?.connected}
	<Section title={tr('Ciśnienie', 'Blood pressure')}>
		<div class="grid max-w-3xl justify-items-start gap-4">
			{#if settings.denied}
				<Callout tone="warning"
					>{tr(
						'Withings odmówił dostępu. Odłącz go i połącz ponownie.',
						'Withings denied access. Disconnect it and connect again.'
					)}</Callout
				>
			{:else if !settings.available}
				<Callout tone="warning"
					>{tr(
						'Synchronizacja z Withings jest wyłączona na serwerze.',
						'Withings sync is turned off on the server.'
					)}</Callout
				>
			{:else}
				<p>{standing}</p>
				{#if settings.retry_at}
					<p class="text-sm text-secondary">
						{tr('Withings prosi o przerwę. Spróbuj po', 'Withings asks for a break. Try after')}
						{recentTime(settings.retry_at)}
					</p>
				{/if}
			{/if}
			{#if settings.incomplete}
				<p role="status" class="text-sm text-secondary">
					{tr('Ostatnio pominięto', 'Last sync skipped')}
					{count(
						settings.incomplete,
						['niepełny pomiar', 'niepełne pomiary', 'niepełnych pomiarów'],
						['incomplete reading', 'incomplete readings']
					)}
				</p>
			{/if}
			<div class="flex flex-wrap gap-2">
				{#if settings.available && !settings.denied}
					<Button disabled={busy} onclick={() => change('sync')} tone="signal"
						>{settings.more
							? tr('Kontynuuj wczytywanie', 'Continue sync')
							: tr('Synchronizuj ciśnienie', 'Sync blood pressure')}</Button
					>
				{/if}
				<Button disabled={busy} onclick={() => (confirmRemoval = true)} tone="stop-quiet"
					>{tr('Odłącz Withings', 'Disconnect Withings')}</Button
				>
			</div>
		</div>
	</Section>
{:else if settings?.available}
	<Section title={tr('Jak połączyć', 'How to connect')}>
		<ol class="max-w-3xl list-decimal space-y-2 ps-5">
			<li>{tr('Naciśnij „Połącz Withings”.', 'Press “Connect Withings”.')}</li>
			<li>
				{tr(
					'Zaloguj się na stronie Withings i pozwól na odczyt pomiarów.',
					'Sign in on the Withings site and allow it to share measurements.'
				)}
			</li>
			<li>
				{tr(
					'Wróć tutaj i naciśnij „Synchronizuj ciśnienie”. Kolejne pomiary wczytujesz tym samym przyciskiem.',
					'Come back here and press “Sync blood pressure”. The same button brings later readings.'
				)}
			</li>
		</ol>
		<div class="mt-5">
			<Button disabled={busy} onclick={() => change('connect')} tone="signal"
				>{tr('Połącz Withings', 'Connect Withings')}</Button
			>
		</div>
	</Section>
{:else if settings}
	<EmptyState
		title={tr('Withings nie jest włączony na serwerze', 'Withings is not set up on the server')}
		description={tr(
			'Wczytuje ciśnienie i tętno z ciśnieniomierza Withings',
			'It imports pressure and pulse from a Withings blood pressure monitor'
		)}
		step={tr(
			'Osoba, która prowadzi serwer, musi dodać klucze Withings',
			'Whoever runs the server needs to add the Withings keys'
		)}
	/>
{:else if !error}
	<Skeleton rows={2} />
{/if}
{#if notice}<p role="status" class="mt-4">{notice}</p>{/if}
{#if error}<div class="mt-4"><FormError message={error} /></div>{/if}

<ConfirmDialog
	bind:open={confirmRemoval}
	title={tr('Odłączyć Withings?', 'Disconnect Withings?')}
	consequence={tr(
		'Usuniemy wszystkie pomiary ciśnienia wczytane z Withings. Ręczne wpisy zostaną. Tego nie da się cofnąć.',
		'This removes all blood pressure readings imported from Withings. Manual entries stay. This cannot be undone.'
	)}
	confirmLabel={tr('Odłącz i usuń pomiary', 'Disconnect and remove readings')}
	tone="stop"
	onconfirm={() => change('remove')}
/>

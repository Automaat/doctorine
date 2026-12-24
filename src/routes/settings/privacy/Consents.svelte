<script lang="ts">
	import { onMount } from 'svelte';
	import {
		Disclosure,
		ErrorState,
		Link,
		Section,
		SettingList,
		SettingRow,
		Skeleton,
		Switch
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { tr } from '$lib/i18n';
	import { consentGroups, keyOf, type Consent } from './consents';
	import Telegram from './Telegram.svelte';

	let { account }: { account: number } = $props();

	let consents = $state<Consent[]>();
	let loading = $state(true);
	/** The state asked for in each change that has not been answered yet. */
	let asked = $state<Record<string, boolean>>({});
	let unconfirmed = $state<string[]>([]);
	/** Changes go out one at a time, so each one builds on the server's latest answer. */
	let line = Promise.resolve();

	const groups = $derived(consentGroups(consents ?? []));
	const busy = $derived(loading || Object.keys(asked).length > 0);
	const problem = $derived(
		tr(
			'Nie udało się potwierdzić zmiany. Sprawdź przełącznik, zanim spróbujesz ponownie.',
			'Consent change unconfirmed. Check the current setting before retrying.'
		)
	);

	onMount(() => {
		void refresh();
	});

	async function refresh() {
		loading = true;
		try {
			consents = await api.get<Consent[]>('/api/consents');
		} catch {
			consents = undefined;
		} finally {
			loading = false;
		}
	}

	function change(consent: Consent) {
		const key = keyOf(consent);
		if (key in asked) return;
		asked[key] = !consent.granted;
		unconfirmed = unconfirmed.filter((other) => other !== key);
		line = line.then(() => save(key));
	}

	async function save(key: string) {
		const granted = asked[key];
		const consent = consents?.find((current) => keyOf(current) === key);
		let confirmed = consent?.granted === granted;
		if (consent && !confirmed) {
			try {
				await api.post('/api/consents', {
					...consent,
					account_id: account,
					granted,
					revision: consent.revision + 1
				});
				confirmed = true;
			} catch {
				confirmed = false;
			}
			await refresh();
		}
		delete asked[key];
		if (!confirmed) unconfirmed = [...unconfirmed, key];
	}
</script>

<p id="consent" class="intro">
	{tr(
		'Włącz tylko to, co chcesz zapisywać. Po wyłączeniu nowe dane przestają się zapisywać, a dotychczasowe zostają. Urządzenia łączysz osobno w',
		'Turn on only what you want to save. Turning a consent off stops new data and keeps what is already saved. You connect devices separately in'
	)}
	<Link href="/settings/connections">{tr('połączeniach', 'connections')}</Link>.
</p>

{#if consents}
	{#each groups as group (group.key)}
		<Section title={group.title} description={group.description}>
			<div class="switches max-w-3xl">
				<SettingList>
					{#each group.rows as { name, why, consent } (keyOf(consent))}
						{const key = $derived(keyOf(consent))}
						<SettingRow
							{name}
							{why}
							unsavedLabel=""
							error={unconfirmed.includes(key) ? problem : null}
						>
							{#snippet control({ id, describedby })}
								<Switch
									bare
									{id}
									aria-describedby={describedby}
									pending={key in asked}
									bind:checked={() => asked[key] ?? consent.granted, () => change(consent)}
								/>
							{/snippet}
						</SettingRow>
					{/each}
				</SettingList>
				{#if group.rows.some(({ consent }) => keyOf(consent) === 'telegram/journal' && consent.granted)}
					<Telegram {account} {refresh} disabled={busy} />
				{/if}
				{#if group.key === 'outdoors'}
					<div class="mt-2">
						<Disclosure summary={tr('Co dostaje Open-Meteo', 'What Open-Meteo receives')}>
							<p class="text-sm text-secondary">
								{tr(
									'Przy każdym odświeżeniu dostaje przybliżony obszar (jeden stopień szerokości i długości), daty, listę pomiarów i adres IP serwera. Nie dostaje danych konta ani dziennika. Codzienne odświeżanie włączasz osobno w dzienniku i wtedy Doctorine zapamiętuje kod obszaru. Wyłączenie zgody je zatrzymuje.',
									'On each refresh it receives a rough area (one degree of latitude and longitude), the dates, the list of measurements and the server’s IP address. It never receives account or journal data. You turn on daily refresh separately in the journal, and Doctorine then keeps the area code. Turning the consent off stops it.'
								)}
							</p>
						</Disclosure>
					</div>
				{/if}
			</div>
		</Section>
	{/each}
{:else if loading}
	<div class="mt-6 max-w-3xl">
		<Skeleton rows={8} label={tr('Wczytuję zgody…', 'Loading consents…')} />
	</div>
{:else}
	<div class="mt-6">
		<ErrorState
			title={tr('Nie udało się wczytać zgód', 'Consents could not load')}
			description={unconfirmed.length
				? problem
				: tr('Sprawdź, czy sesja trwa, i spróbuj ponownie', 'Check that you are still signed in')}
			onretry={refresh}
		/>
	</div>
{/if}

<style>
	.intro {
		max-inline-size: 44rem;
		color: var(--sui-text-secondary);
	}
	/* SUI 0.3.1 keeps a lone checkbox beside its words on a phone but misses a switch. */
	.switches :global(.sui-setting-row:has(.sui-switch) > .sui-setting-say) {
		flex-basis: 0;
		min-inline-size: 0;
	}
	.switches :global(.sui-setting-row:has(.sui-switch) > .sui-setting-value) {
		flex: none;
	}
	/* It also draws the track above the native hit target. */
	.switches :global(.sui-switch-track) {
		pointer-events: none;
	}
</style>

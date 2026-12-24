<script lang="ts">
	import {
		BackLink,
		Disclosure,
		EmptyState,
		ErrorState,
		Link,
		Pill,
		Section
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { tr } from '$lib/i18n';
	import { metricName } from '$lib/metrics';
	import { recentTime } from '$lib/recent';
	import Page from '$lib/ui/Page.svelte';
	import { delayed, type Sync } from '../../../weekly/review';
	import { garminLast, garminStanding, stateName } from '../services';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const syncs = $derived(data.syncs ?? []);
	const standing = $derived(garminStanding(syncs));
	const last = $derived(garminLast(syncs)?.last_success);
	const byName = (left: Sync, right: Sync) =>
		metricName(left.metric).localeCompare(metricName(right.metric));
	const late = $derived(
		syncs.filter((sync) => sync.state !== 'ok' || delayed(sync)).toSorted(byName)
	);
	const fresh = $derived(syncs.filter((sync) => !late.includes(sync)).toSorted(byName));

	function reason({ state }: Sync): string {
		const reasons: Record<string, string> = {
			denied: tr('Garmin odmówił dostępu', 'Garmin denied access'),
			failed: tr('Nie udało się pobrać', 'Could not be loaded'),
			unsupported: tr('Zegarek tego nie mierzy', 'The watch does not measure it')
		};
		return reasons[state] ?? tr('Brak nowych danych', 'No new data');
	}
	const when = (sync: Sync) =>
		sync.last_success
			? `${tr('ostatnio', 'latest')} ${recentTime(sync.last_success)}`
			: tr('jeszcze nic nie przyszło', 'nothing received yet');
</script>

{#snippet rows(items: Sync[])}
	<ul role="list" class="rows">
		{#each items as sync (sync.profile + sync.metric)}
			<li>
				<span>{metricName(sync.metric)}</span>
				<span class="text-sm text-secondary"
					>{sync.state === 'ok' ? when(sync) : `${reason(sync)}, ${when(sync)}`}</span
				>
			</li>
		{/each}
	</ul>
{/snippet}

<Page title="Garmin">
	{#snippet kicker()}<BackLink
			href="/settings/connections"
			label={tr('Połączenia', 'Connections')}
		/>{/snippet}

	{#if data.syncs === null}
		<ErrorState
			title={tr('Nie udało się sprawdzić zegarka', 'The watch could not be checked')}
			description={tr('Spróbuj ponownie za chwilę', 'Try again in a moment')}
			onretry={() => invalidateAll()}
		/>
	{:else if syncs.length}
		<p class="flex flex-wrap items-center gap-2">
			<Pill tone={standing.state === 'connected' ? 'success' : 'warning'}
				>{stateName(standing.state)}</Pill
			>
			<span
				>{[standing.note, last && `${tr('Ostatnie dane', 'Latest data')} ${recentTime(last)}`]
					.filter(Boolean)
					.join('. ')}</span
			>
		</p>
		{#if late.length}
			<Section title={tr('Bez nowych danych', 'Without new data')} count={late.length}>
				{@render rows(late)}
			</Section>
		{/if}
		{#if fresh.length}
			<Section title={tr('Aktualne pomiary', 'Up-to-date measurements')} count={fresh.length}>
				<Disclosure class="max-w-3xl" summary={tr('Pokaż listę', 'Show the list')}>
					{@render rows(fresh)}
				</Disclosure>
			</Section>
		{/if}
		<Section title={tr('Co się zapisuje', 'What is saved')}>
			<p class="max-w-3xl">
				{tr(
					'Zegarek synchronizuje się sam dwa razy dziennie. Stres i godziny snu wymagają',
					'The watch syncs on its own twice a day. Stress and sleep times need'
				)}
				<Link href="/settings/privacy">{tr('osobnych zgód', 'separate consents')}</Link>. {tr(
					'Połączenie zatrzymuje się na serwerze.',
					'The connection is stopped on the server.'
				)}
			</p>
		</Section>
	{:else}
		<EmptyState
			title={tr('Zegarek nie jest połączony', 'The watch is not connected')}
			description={tr(
				'Po połączeniu sen, tętno, kroki i treningi zapisują się same',
				'Once connected, sleep, heart rate, steps and training are saved on their own'
			)}
			step={tr(
				'Osoba, która prowadzi serwer, musi włączyć na nim synchronizację Garmin',
				'Whoever runs the server needs to turn on Garmin sync there'
			)}
		/>
	{/if}
</Page>

<style>
	.rows {
		max-inline-size: 48rem;
	}
	.rows li {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0 var(--sui-space-4);
		padding-block: var(--sui-space-2);
	}
	.rows li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
</style>

<script lang="ts">
	import { ObjectList, ObjectRow, Pill, Section } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import { services, stateName, type Service, type State } from './services';

	let { data }: { data: PageData } = $props();

	const all = $derived(services(data.answers, data.now));
	const active = $derived(all.filter(({ state }) => state !== 'disconnected'));
	const available = $derived(all.filter(({ state }) => state === 'disconnected'));
	const tones = {
		connected: 'success',
		attention: 'warning',
		disconnected: 'neutral'
	} as const satisfies Record<State, string>;
</script>

{#snippet list(items: Service[])}
	<ObjectList class="max-w-3xl">
		{#each items as { href, name, state, note } (href)}
			<ObjectRow {href}>
				{#snippet main()}
					<span class="block font-semibold">{name}</span>
					<span class="block text-sm text-secondary">{note}</span>
				{/snippet}
				{#snippet side()}
					{#if state}<Pill tone={tones[state]}>{stateName(state)}</Pill>{/if}
				{/snippet}
			</ObjectRow>
		{/each}
	</ObjectList>
{/snippet}

<Page title={tr('Połączenia', 'Connections')}>
	{#if active.length}
		<Section title={tr('Twoje źródła', 'Your sources')}>{@render list(active)}</Section>
	{/if}
	{#if available.length}
		<Section title={tr('Możesz też połączyć', 'You can also connect')}>
			{@render list(available)}
		</Section>
	{/if}
</Page>

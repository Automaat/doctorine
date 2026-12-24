<script lang="ts">
	import { BackLink, Button } from '@smykla-skalski/sui';
	import { page } from '$app/state';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import DeviceSync from '../../DeviceSync.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let pairing = $state(page.url.searchParams.has('add'));
</script>

<Page title={tr('Telefon i komputer', 'Phone and computer')}>
	{#snippet kicker()}<BackLink
			href="/settings/connections"
			label={tr('Połączenia', 'Connections')}
		/>{/snippet}
	{#snippet actions()}
		<Button tone="signal" onclick={() => (pairing = true)}
			>{tr('Połącz urządzenie', 'Connect a device')}</Button
		>
	{/snippet}
	{#if data.user}
		{#key data.user.id}
			<DeviceSync account={data.user.id} bind:pairing />
		{/key}
	{/if}
</Page>

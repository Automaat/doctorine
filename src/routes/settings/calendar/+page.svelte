<script lang="ts">
	import { BackLink } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import Calendar from './Calendar.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

<Page title={tr('Kalendarz Google', 'Google Calendar')}>
	{#snippet kicker()}<BackLink
			href="/settings/connections"
			label={tr('Połączenia', 'Connections')}
		/>{/snippet}
	{#if data.user}
		{#key data.user.id}
			<Calendar account={data.user.id} />
		{/key}
	{/if}
</Page>

<script lang="ts">
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import Consents from './Consents.svelte';

	let { data }: { data: PageData } = $props();
</script>

<Page title={tr('Zgody', 'Consents')}>
	{#if data.user}
		{#key data.user.id}
			<Consents account={data.user.id} />
		{/key}
	{/if}
</Page>

<script lang="ts">
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import Assistant from './Assistant.svelte';

	let { data }: { data: PageData } = $props();
</script>

<Page
	title={tr('Asystent', 'Assistant')}
	description={tr(
		'Jedno krótkie pytanie dziennie i przegląd Twoich porównań',
		'One short question a day and a look at your comparisons'
	)}
>
	{#if data.user}
		{#key data.user.id}<Assistant account={data.user.id} />{/key}
	{/if}
</Page>

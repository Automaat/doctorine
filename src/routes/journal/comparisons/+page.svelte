<script lang="ts">
	import { page } from '$app/state';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import Report from './Report.svelte';

	let { data }: { data: PageData } = $props();
</script>

<Page
	title={tr('Porównania', 'Comparisons')}
	description={tr(
		'Zestawiamy podobne dni, na przykład po krótkim i po długim śnie, i sprawdzamy, czym się różnią',
		'We put similar days side by side, such as after short and long sleep, and check how they differ'
	)}
>
	{#if data.user}
		{#key data.user.id}
			<Report account={data.user.id} initial={page.url.searchParams.get('question') ?? ''} />
		{/key}
	{/if}
</Page>

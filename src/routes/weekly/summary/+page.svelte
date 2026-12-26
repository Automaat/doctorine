<script lang="ts">
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import WeeklyDigest from '../WeeklyDigest.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

<Page title={tr('Tydzień', 'Weekly review')}>
	{#if data.user}
		{#key data.user.id}
			<WeeklyDigest shortcut account={data.user.id} end={data.today} today={data.today} />
		{/key}
	{/if}
</Page>

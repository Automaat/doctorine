<script lang="ts">
	import { page } from '$app/state';
	import type { PageData } from './$types';
	import Timeline from './Timeline.svelte';

	let { data }: { data: PageData } = $props();
</script>

{#if data.user}
	{#key data.user.id}
		<Timeline
			account={data.user.id}
			initial={page.url.searchParams.get('from') ?? ''}
			adding={page.url.searchParams.has('add')}
		/>
	{/key}
{/if}

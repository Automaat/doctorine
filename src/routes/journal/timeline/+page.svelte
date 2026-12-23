<script lang="ts">
	import { PageHeader, Button } from '@smykla-skalski/sui';
	import { page } from '$app/state';
	import Timeline from './Timeline.svelte';
	import type { PageData } from './$types';
	let { data }: { data: PageData } = $props();
</script>

<section class="space-y-5">
	<PageHeader
		title="Travel and daily context"
		description="Review local days without recording locations. Only you can confirm a trip."
	/>
	<Button href="/journal#consent">Journal and consent settings</Button>
	{#if data.user}
		{#key data.user.id}<Timeline
				account={data.user.id}
				initial={page.url.searchParams.get('from') ?? ''}
			/>{/key}
	{/if}
</section>

<script lang="ts">
	import { PageHeader, Button } from '@smykla-skalski/sui';
	import { page } from '$app/state';
	import Report from './Report.svelte';
	import type { PageData } from './$types';
	let { data }: { data: PageData } = $props();
</script>

<section class="space-y-5">
	<PageHeader
		title="Porównania"
		description="Sprawdź, które dni da się porównać i czego jeszcze brakuje."
	/>
	<div class="flex flex-wrap gap-2">
		<Button href="/journal">Dziennik i zgody</Button>
		<Button href="/journal/timeline">Okresy i podróże</Button>
	</div>
	{#if data.user}
		{#key data.user.id}<Report
				account={data.user.id}
				initial={page.url.searchParams.get('question') ?? ''}
			/>{/key}
	{/if}
</section>

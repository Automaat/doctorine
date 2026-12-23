<script lang="ts">
	import { PageHeader } from '@smykla-skalski/sui';
	import Journal from './Journal.svelte';
	import type { PageData } from './$types';
	let { data }: { data: PageData } = $props();
</script>

<section class="space-y-5">
	<PageHeader title="Journal" description="Record a moment or a change during the day." />
	{#if data.user}
		{#key data.user.id}<Journal account={data.user.id} />{/key}
	{/if}
</section>

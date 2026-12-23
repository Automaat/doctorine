<script lang="ts">
	import { PageHeader, Button } from '@smykla-skalski/sui';
	import Assistant from './Assistant.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

<svelte:head><title>Asystent dziennika · Doctorine</title></svelte:head>
<section class="space-y-5">
	<PageHeader
		title="Asystent dziennika"
		description="Jedno opcjonalne pytanie i porównania z Twojego dziennika."
	/>
	<Button href="/journal">Dziennik i zgody</Button>
	{#if data.user}
		{#key data.user.id}<Assistant account={data.user.id} />{/key}
	{/if}
</section>

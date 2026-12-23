<script lang="ts">
	import Calendar from './Calendar.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

<svelte:head><title>Google Calendar · Doctorine</title></svelte:head>

{#if data.user}
	{#key data.user.id}
		<Calendar account={data.user.id} />
	{/key}
{/if}

<script lang="ts">
	import type { PageData } from './$types';
	import Journal from './Journal.svelte';

	let { data }: { data: PageData } = $props();
</script>

{#if data.user}
	{#key data.user.id}<Journal account={data.user.id} />{/key}
{/if}

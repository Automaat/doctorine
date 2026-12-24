<script lang="ts">
	import type { PageData } from './$types';
	import Overview from './Overview.svelte';
	import Single from './Single.svelte';

	let { data }: { data: PageData } = $props();
</script>

{#if data.view === 'one'}
	<Single {...data} />
{:else}
	<Overview {...data} />
{/if}

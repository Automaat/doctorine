<script lang="ts">
	import { BackLink } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import HomeAssistant from '../../HomeAssistant.svelte';
</script>

<Page title="Home Assistant">
	{#snippet kicker()}<BackLink
			href="/settings/connections"
			label={tr('Połączenia', 'Connections')}
		/>{/snippet}
	<HomeAssistant />
</Page>

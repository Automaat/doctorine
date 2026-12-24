<script lang="ts">
	import { BackLink } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import WithingsSettings from '$lib/WithingsSettings.svelte';
</script>

<Page title="Withings">
	{#snippet kicker()}<BackLink
			href="/settings/connections"
			label={tr('Połączenia', 'Connections')}
		/>{/snippet}
	<WithingsSettings />
</Page>

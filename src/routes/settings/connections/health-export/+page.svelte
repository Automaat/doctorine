<script lang="ts">
	import { BackLink } from '@smykla-skalski/sui';
	import HealthExportSettings from '$lib/HealthExportSettings.svelte';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
</script>

<Page title="Health Auto Export">
	{#snippet kicker()}<BackLink
			href="/settings/connections"
			label={tr('Połączenia', 'Connections')}
		/>{/snippet}
	<HealthExportSettings />
</Page>

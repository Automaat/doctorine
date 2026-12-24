<script lang="ts">
	import { Section, SegmentedControl, ThemeSwitch } from '@smykla-skalski/sui';
	import { chooseLocale, locale, parseLocale, tr } from '$lib/i18n';
	import ReminderSettings from '$lib/ReminderSettings.svelte';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import HealthProfile from './HealthProfile.svelte';

	let { data }: { data: PageData } = $props();
</script>

<Page title={tr('Ustawienia', 'Settings')}>
	<Section
		title={tr('Język i wygląd', 'Language and look')}
		description={tr('Tylko na tym urządzeniu', 'On this device only')}
	>
		<div class="flex flex-wrap gap-x-12 gap-y-5 pt-1">
			<SegmentedControl
				label={tr('Język', 'Language')}
				options={[
					{ value: 'pl', label: 'Polski' },
					{ value: 'en', label: 'English' }
				]}
				bind:value={() => locale(), (next) => chooseLocale(parseLocale(next))}
			/>
			<ThemeSwitch system hideLabel={false} />
		</div>
	</Section>

	<ReminderSettings />

	{#if data.user}
		{#key data.user.id}
			<HealthProfile userId={data.user.id} />
		{/key}
	{/if}
</Page>

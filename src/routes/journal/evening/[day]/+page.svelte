<script lang="ts">
	import { tr } from '$lib/i18n';
	import { formatDate } from '$lib/format';
	import Page from '$lib/ui/Page.svelte';
	import EveningForm from '../../EveningForm.svelte';
	import type { PageData } from './$types';
	let { data }: { data: PageData } = $props();
</script>

<Page title={tr('Podsumuj dzień', 'Review the day')} description={formatDate(data.day)}>
	{#if data.user && data.summary}
		{#key data.user.id + '/' + data.day}
			<p class="text-secondary mb-3">
				{tr('Konto', 'Account')} · {data.user.name || data.user.username}
			</p>
			<EveningForm account={data.user.id} day={data.day} {...data.summary} />
		{/key}
	{:else}
		<p>
			{tr('Aby zapisać podsumowanie, włącz dziennik.', 'Turn on the journal to save a summary.')}
		</p>
		<a class="underline" href="/journal">{tr('Otwórz dziennik', 'Open journal')}</a>
	{/if}
</Page>

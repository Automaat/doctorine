<script lang="ts">
	import { Button } from '@smykla-skalski/sui';
	import { page } from '$app/state';
	import { tr } from '$lib/i18n';
	import { serverText } from '$lib/serverText';
	import Page from '$lib/ui/Page.svelte';

	const missing = $derived(page.status === 404);
</script>

<Page
	title={missing
		? tr('Nie ma takiej strony', 'Page not found')
		: tr('Coś poszło nie tak', 'Something went wrong')}
>
	<p class="mb-4 text-secondary">
		{missing
			? tr(
					'Mogła zostać usunięta albo adres jest niepełny.',
					'It may have been removed, or the address is incomplete.'
				)
			: serverText(page.error?.message ?? tr('Nieznany błąd', 'Unexpected error'))}
	</p>
	<div class="flex flex-wrap gap-2">
		<Button href="/" tone="signal">{tr('Wróć do Dziś', 'Back to Today')}</Button>
		{#if !missing}<Button onclick={() => location.reload()}
				>{tr('Spróbuj ponownie', 'Try again')}</Button
			>{/if}
	</div>
</Page>

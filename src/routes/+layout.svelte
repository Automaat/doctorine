<script lang="ts">
	import '@smykla-skalski/sui/styles.css';
	import '../app.css';
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { AppShell, Button, IconButton, SideNav, SkipLink, Toaster } from '@smykla-skalski/sui';
	import { parseLocale, tr } from '$lib/i18n';
	import { areaAt, sections } from '$lib/navigation';
	import { useWords } from '$lib/suiWords';
	import BottomNav from '$lib/ui/BottomNav.svelte';
	import type { LayoutData } from './$types';

	let { children, data }: { children: import('svelte').Snippet; data: LayoutData } = $props();

	untrack(() => useWords(parseLocale(data.locale)));

	const path = $derived(page.url.pathname);
	const area = $derived(areaAt(path));
	let collapsed = $state(false);
	let drawerOpen = $state(false);
	let more = $state<HTMLButtonElement | null>(null);

	/** The phone hides the shell's own menu button, so focus returns to the one that opened the drawer. */
	function returnFocus(open: boolean) {
		if (!open && document.activeElement === document.body) more?.focus({ preventScroll: true });
	}
</script>

{#if path === '/login'}
	{@render children()}
{:else}
	<SkipLink href="#content" />
	<AppShell
		title={area?.label ?? 'Doctorine'}
		landmark="none"
		bind:collapsed
		bind:drawerOpen
		onopenchange={returnFocus}
	>
		{#snippet sidebar()}
			<SideNav title="Doctorine" sections={sections()} current={area?.href}>
				{#snippet foot()}
					{#if data.user}
						<form method="POST" action="/logout" class="flex items-center justify-between gap-2">
							{#if collapsed}
								<IconButton type="submit" icon="sign-out" label={tr('Wyloguj', 'Log out')} />
							{:else}
								<span class="truncate text-sm">{data.user.name || data.user.username}</span>
								<Button type="submit" tone="ghost">{tr('Wyloguj', 'Log out')}</Button>
							{/if}
						</form>
					{/if}
				{/snippet}
			</SideNav>
		{/snippet}
		<main id="content" tabindex="-1">
			{@render children()}
		</main>
	</AppShell>
	<BottomNav {path} open={drawerOpen} bind:more onmore={() => (drawerOpen = true)} />
{/if}
<Toaster />

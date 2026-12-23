<script lang="ts">
	import '@smykla-skalski/sui/styles.css';
	import '../app.css';
	import { page } from '$app/state';
	import {
		AppShell,
		Button,
		IconButton,
		SideNav,
		SkipLink,
		type NavSection
	} from '@smykla-skalski/sui';
	import type { LayoutData } from './$types';

	let { children, data }: { children: import('svelte').Snippet; data: LayoutData } = $props();

	const sections: NavSection[] = [
		{
			items: [
				{ href: '/', label: 'Dashboard', icon: 'gauge' },
				{ href: '/weekly', label: 'Weekly', icon: 'calendar' },
				{ href: '/history', label: 'History', icon: 'history' }
			]
		},
		{
			label: 'Records',
			items: [
				{ href: '/documents', label: 'Documents', icon: 'file' },
				{ href: '/examinations', label: 'Exams', icon: 'file-valid' },
				{ href: '/visit', label: 'Visit summary', short: 'Visit', icon: 'plan' },
				{ href: '/illnesses', label: 'Illnesses', icon: 'book' }
			]
		},
		{
			label: 'Tracking',
			items: [
				{ href: '/journal', label: 'Journal', icon: 'book' },
				{ href: '/supplements', label: 'Supplements', icon: 'tag' },
				{ href: '/treatments', label: 'Treatments', icon: 'editor' },
				{ href: '/weights', label: 'Weight', icon: 'sliders' },
				{ href: '/measurements', label: 'Measurements', short: 'Measures', icon: 'calendar' },
				{ href: '/blood-pressure', label: 'Pressure', icon: 'gauge' },
				{ href: '/experiments', label: 'Habits', icon: 'check' }
			]
		},
		{ items: [{ href: '/settings', label: 'Settings', icon: 'gear' }] }
	];
	const pages = sections.flatMap((section) => section.items);
	const current = $derived(
		pages.find(({ href }) => page.url.pathname === href || page.url.pathname.startsWith(href + '/'))
	);
	let collapsed = $state(false);
</script>

{#if page.url.pathname === '/login'}
	{@render children()}
{:else}
	<SkipLink href="#content" />
	<AppShell title={current?.label ?? 'Doctorine'} landmark="none" bind:collapsed>
		{#snippet sidebar()}
			<SideNav title="Doctorine" {sections} current={current?.href}>
				{#snippet foot()}
					{#if data.user}
						<form method="POST" action="/logout" class="flex items-center justify-between gap-2">
							{#if collapsed}
								<IconButton type="submit" icon="sign-out" label="Logout" />
							{:else}
								<span class="truncate text-sm">{data.user.name || data.user.username}</span>
								<Button type="submit" tone="ghost">Logout</Button>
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
{/if}

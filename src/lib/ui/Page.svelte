<script lang="ts">
	import type { Snippet } from 'svelte';
	import { PageHeader, Tabs } from '@smykla-skalski/sui';
	import { page } from '$app/state';
	import { areaAt, tabAt } from '$lib/navigation';

	let {
		title,
		description,
		kicker,
		status,
		facts,
		actions,
		children
	}: {
		title: string;
		description?: string;
		/** A `BackLink` on a detail page. */
		kicker?: Snippet;
		status?: Snippet;
		facts?: Snippet;
		actions?: Snippet;
		children: Snippet;
	} = $props();

	const path = $derived(page.url.pathname);
	const area = $derived(areaAt(path));
	const current = $derived(area && tabAt(area, path));
</script>

<svelte:head><title>{title} · Doctorine</title></svelte:head>

<!--
@component
The frame of every signed-in page: its title, its one main action and, when its area holds more
than one page, the tabs between them.
-->
{#snippet above()}
	<span class="block pb-2">{@render kicker?.()}</span>
{/snippet}

{#snippet tabs()}
	{#if area?.tabs}<Tabs label={area.label} items={area.tabs} {current} />{/if}
{/snippet}

<div class="page">
	<PageHeader
		{title}
		{description}
		kicker={kicker ? above : undefined}
		{status}
		{facts}
		{actions}
		tabs={area?.tabs ? tabs : undefined}
	/>
	{@render children()}
</div>

<style>
	/* SUI spaces sections from each other. This spaces one from other content above it. */
	.page > :global(:not(.sui-section, .sui-page-header) + .sui-section) {
		margin-block-start: var(--sui-rhythm-section-gap);
	}
</style>

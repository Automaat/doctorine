<script lang="ts">
	import { Icon } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import { areaAt, areas } from '$lib/navigation';

	let {
		path,
		open,
		more = $bindable(null),
		onmore
	}: {
		path: string;
		/** Whether the drawer is open. */
		open: boolean;
		more?: HTMLButtonElement | null;
		onmore: () => void;
	} = $props();

	const all = $derived(areas());
	const places = $derived([all.today, all.journal, all.results, all.measurements]);
	const current = $derived(areaAt(path)?.href);
</script>

<!--
@component
The four places a reader opens every day, within thumb reach on a phone. "Więcej" opens the
drawer that holds every place.
-->
<nav class="bottom" aria-label={tr('Główne miejsca', 'Main places')}>
	{#each places as place (place.href)}
		<a href={place.href} aria-current={current === place.href ? 'page' : undefined}>
			<Icon name={place.icon} size="md" />
			<span>{place.label}</span>
		</a>
	{/each}
	<button
		bind:this={more}
		type="button"
		aria-expanded={open}
		aria-current={current && !places.some(({ href }) => href === current) ? 'true' : undefined}
		onclick={onmore}
	>
		<Icon name="more" size="md" />
		<span>{tr('Więcej', 'More')}</span>
	</button>
</nav>

<style>
	.bottom {
		display: none;
	}
	@media (max-width: 47.9375rem) {
		/* Keep keyboard focus and its outline above the fixed bar. */
		:global(html):has(.bottom) {
			--bottom-nav-height: 3.5rem;
			scroll-padding-block-end: calc(
				var(--bottom-nav-height) + 0.5rem + env(safe-area-inset-bottom)
			);
		}
		.bottom {
			position: fixed;
			inset-inline: 0;
			inset-block-end: 0;
			z-index: var(--sui-layer-sticky, 20);
			display: grid;
			grid-template-columns: repeat(5, minmax(0, 1fr));
			padding-block-end: env(safe-area-inset-bottom);
			border-block-start: var(--sui-stroke) solid var(--sui-border-band);
			background: var(--sui-surface-base);
		}
	}
	.bottom > * {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 0.25rem;
		min-inline-size: 0;
		min-block-size: var(--bottom-nav-height);
		padding: 0.25rem;
		border: 0;
		background: none;
		color: var(--sui-text-muted);
		font: 600 0.6875rem / 1rem var(--sui-sans);
		text-align: center;
		text-decoration: none;
		cursor: pointer;
		user-select: none;
	}
	.bottom > [aria-current] {
		color: var(--sui-link);
	}
	.bottom > :focus-visible {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-inset);
	}
	.bottom > :active {
		background: var(--sui-interactive-pressed);
	}
</style>

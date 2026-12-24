<script lang="ts">
	import { Button, Icon, IconButton, Popover } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import { nearbyWeeks } from './review';

	const uid = $props.id();

	let { end, today }: { end: string; today: string } = $props();

	const weeks = $derived(nearbyWeeks(end, today));
	let picking = $state(false);
	let anchor = $state<HTMLButtonElement | null>(null);
</script>

<!--
@component
Steps between weeks. The calendar button opens a date field for a jump further away.
-->
<div class="picker">
	<Button
		href={weeks.previous ?? ''}
		disabled={!weeks.previous}
		data-sveltekit-keepfocus
		aria-label={tr('Poprzedni tydzień', 'Previous week')}
	>
		{#snippet icon()}<Icon name="chevron-left" size="sm" />{/snippet}
		{tr('Poprzedni', 'Previous')}
	</Button>
	<Button
		href={weeks.next ?? ''}
		disabled={!weeks.next}
		data-sveltekit-keepfocus
		aria-label={tr('Następny tydzień', 'Next week')}
	>
		{tr('Następny', 'Next')}
		{#snippet trailing()}<Icon name="chevron-right" size="sm" />{/snippet}
	</Button>
	<IconButton
		icon="calendar"
		toolbar
		label={tr('Wybierz datę', 'Choose a date')}
		aria-haspopup="dialog"
		aria-expanded={picking}
		popovertarget={uid}
		bind:element={anchor}
	/>
</div>

<Popover
	id={uid}
	bind:open={picking}
	{anchor}
	align="end"
	role="dialog"
	aria-label={tr('Wybierz tydzień', 'Choose a week')}
>
	<form class="grid gap-3 p-3" method="GET" action="/weekly" onsubmit={() => (picking = false)}>
		<label class="field-label"
			><span>{tr('Ostatni dzień tygodnia', 'Week ending')}</span>
			<input
				class="native-field"
				type="date"
				name="end"
				value={end}
				min="0001-01-14"
				max={today}
				required
			/>
		</label>
		<Button type="submit" tone="signal">{tr('Pokaż tydzień', 'Show week')}</Button>
	</form>
</Popover>

<style>
	.picker {
		display: flex;
		align-items: center;
		gap: var(--sui-space-2);
	}
</style>

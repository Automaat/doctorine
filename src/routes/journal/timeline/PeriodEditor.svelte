<script lang="ts">
	import { Section, Button } from '@smykla-skalski/sui';
	import { untrack } from 'svelte';
	import { labels, type Period } from './timeline';
	let {
		initial,
		busy,
		save,
		cancel
	}: {
		initial: Period;
		busy: boolean;
		save: (period: Period) => Promise<void>;
		cancel: () => void;
	} = $props();
	const original = untrack(() => initial);
	let label = $state(original.context);
	let startDay = $state(original.observed_at.slice(0, 10));
	let startClock = $state(original.observed_at.slice(11));
	let endDay = $state(original.ended_at?.slice(0, 10) ?? '');
	let endClock = $state(original.ended_at?.slice(11) ?? '');
	function submit(e: SubmitEvent) {
		e.preventDefault();
		const travel = label === 'travel';
		const observed_at = startDay + 'T' + startClock;
		const ended_at = endDay ? endDay + 'T' + endClock : undefined;
		if (
			travel &&
			!window.confirm(
				'Confirm travel from ' +
					observed_at +
					(ended_at ? ' with return on ' + ended_at : ' with no return recorded') +
					'?'
			)
		)
			return;
		void save({
			...original,
			context: label,
			observed_at,
			ended_at,
			confirmed: travel || undefined
		});
	}
</script>

<Section title={original.revision ? 'Correct period' : 'New period'}>
	<form class="space-y-3" onsubmit={submit}>
		<label class="field-label"
			>Manual label<select class="native-field" bind:value={label} disabled={busy}
				>{#each labels as item}<option value={item}>{item}</option>{/each}</select
			></label
		>
		<p class="text-sm text-secondary">
			Use local time with seconds and UTC offset, for example 09:00:00+05:45. Check both offsets if
			the clock changed.
		</p>
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="field-label"
				>Start date<input
					class="native-field"
					type="date"
					required
					min="0001-01-01"
					max="9999-12-31"
					disabled={busy}
					bind:value={startDay}
				/></label
			>
			<label class="field-label"
				>Start time and offset<input
					class="native-field"
					required
					disabled={busy}
					bind:value={startClock}
				/></label
			>
			<label class="field-label"
				>{label === 'travel' ? 'Return date' : 'Last date'} (optional)<input
					class="native-field"
					type="date"
					min="0001-01-01"
					max="9999-12-31"
					disabled={busy}
					bind:value={endDay}
				/></label
			>
			<label class="field-label"
				>{label === 'travel' ? 'Return' : 'End'} time and offset<input
					class="native-field"
					placeholder="18:00:00+01:00"
					required={!!endDay}
					disabled={busy || !endDay}
					bind:value={endClock}
				/></label
			>
		</div>
		<p class="text-sm text-secondary">
			{label === 'travel'
				? 'An empty return keeps the trip open. Correct the period when you return.'
				: 'An empty last date covers only the start day.'}
		</p>
		<Button type="submit" disabled={busy} tone="signal"
			>{label === 'travel' ? 'Review trip' : 'Save period'}</Button
		>
		<Button type="button" disabled={busy} onclick={cancel}>Cancel</Button>
	</form>
</Section>

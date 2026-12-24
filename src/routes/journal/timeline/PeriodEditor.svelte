<script lang="ts">
	import { untrack } from 'svelte';
	import { Checkbox, Disclosure, Field, Select } from '@smykla-skalski/sui';
	import { formatDate, formatRange } from '$lib/format';
	import { tr } from '$lib/i18n';
	import FormModal from '$lib/ui/FormModal.svelte';
	import { contexts, localOffset, offsetOf } from '../journal';
	import type { Period } from './timeline';

	let {
		initial,
		save,
		close
	}: {
		initial: Period;
		/** Saves the period. Throwing keeps the dialog open and shows the message. */
		save: (period: Period) => Promise<void>;
		/** Runs once the dialog has closed, after a save or a cancel. */
		close: () => void;
	} = $props();
	const original = untrack(() => initial);
	const seed = (saved: string | undefined, time: string) => ({
		day: saved?.slice(0, 10) ?? '',
		time: saved?.slice(11, 16) ?? time,
		offset: saved ? offsetOf(saved) : (localOffset(original.observed_at.slice(0, 16)) ?? '+00:00')
	});

	let open = $state(true);
	let label = $state(original.context);
	let start = $state(seed(original.observed_at, '12:00'));
	let end = $state(seed(original.ended_at, '23:59'));
	let exact = $state(false);
	let confirmed = $state(false);
	const travel = $derived(label === 'travel');
	const dates = $derived(
		end.day && end.day !== start.day ? formatRange(start.day, end.day) : formatDate(start.day)
	);

	$effect(() => {
		if (!open) untrack(close);
	});

	/** Follows the reader's own clock when a date moves, unless the offset came from elsewhere. */
	const own = [start, end].map(({ day, time, offset }) =>
		!day || localOffset(`${day}T${time}`) === offset ? offset : undefined
	);
	function moved(edge: typeof start, index: number) {
		confirmed = false;
		if (edge.offset === own[index])
			edge.offset = own[index] = localOffset(`${edge.day}T${edge.time}`) ?? edge.offset;
	}

	/** Keeps the seconds of a saved clock time that nobody changed. */
	function stamp({ day, time, offset }: typeof start, saved?: string) {
		const kept = saved && saved.slice(11, 16) === time && offsetOf(saved) === offset;
		return day + (kept ? saved.slice(10) : `T${time}:00${offset}`);
	}

	async function submit() {
		const clock = /^[+-](?:0\d|1[0-4]):[0-5]\d$/;
		const edges = end.day ? [start, end] : [start];
		if (edges.some(({ time, offset }) => !time || !clock.test(offset))) {
			exact = true;
			throw new Error(tr('Sprawdź godziny i strefę czasową', 'Check the times and the time zone'));
		}
		await save({
			...original,
			context: label,
			observed_at: stamp(start, original.observed_at),
			ended_at: end.day ? stamp(end, original.ended_at) : undefined,
			confirmed: travel || undefined
		});
	}
</script>

{#snippet edge(name: string, value: typeof start)}
	<label class="field-label"
		><span>{name}, {tr('godzina', 'time')}</span>
		<input
			class="native-field"
			type="time"
			bind:value={value.time}
			oninput={() => (confirmed = false)}
		/>
	</label>
	<Field
		label={`${name}, ${tr('przesunięcie UTC', 'UTC offset')}`}
		bind:value={value.offset}
		placeholder="+01:00"
		autocomplete="off"
		oninput={() => (confirmed = false)}
	/>
{/snippet}

<FormModal
	bind:open
	title={original.revision ? tr('Popraw okres', 'Correct period') : tr('Nowy okres', 'New period')}
	submitLabel={tr('Zapisz okres', 'Save period')}
	save={submit}
>
	<label class="field-label"
		><span>{tr('Rodzaj', 'Type')}</span>
		<Select
			bind:value={label}
			options={Object.entries(contexts()).map(([value, name]) => ({ value, label: name }))}
			onchange={() => (confirmed = false)}
		/>
	</label>
	<div class="pair">
		<label class="field-label"
			><span>{travel ? tr('Wyjazd', 'Departure') : tr('Pierwszy dzień', 'First day')}</span>
			<input
				class="native-field"
				type="date"
				required
				min="0001-01-01"
				max="9999-12-31"
				bind:value={start.day}
				oninput={() => moved(start, 0)}
			/>
		</label>
		<label class="field-label"
			><span
				>{travel
					? tr('Powrót (opcjonalnie)', 'Return (optional)')
					: tr('Ostatni dzień (opcjonalnie)', 'Last day (optional)')}</span
			>
			<input
				class="native-field"
				type="date"
				min="0001-01-01"
				max="9999-12-31"
				bind:value={end.day}
				oninput={() => moved(end, 1)}
			/>
		</label>
	</div>
	<p class="text-sm text-secondary">
		{travel
			? tr(
					'Bez daty powrotu podróż trwa dalej. Uzupełnij ją po powrocie.',
					'Without a return date the trip stays open. Add it when you are back.'
				)
			: tr(
					'Bez ostatniego dnia okres obejmuje jeden dzień.',
					'Without a last day the period covers one day.'
				)}
	</p>
	<Disclosure
		summary={tr('Godziny i strefa czasowa', 'Times and time zone')}
		hint={`${start.time}, UTC${start.offset}`}
		bind:open={exact}
	>
		<div class="pair">
			{@render edge(travel ? tr('Wyjazd', 'Departure') : tr('Początek', 'Start'), start)}
			{#if end.day}
				{@render edge(travel ? tr('Powrót', 'Return') : tr('Koniec', 'End'), end)}
			{/if}
		</div>
	</Disclosure>
	{#if travel}
		<Checkbox
			required
			bind:checked={confirmed}
			label={`${tr('Potwierdzam podróż', 'I confirm this trip')}: ${dates}${end.day ? '' : `, ${tr('bez daty powrotu', 'no return date')}`}`}
		/>
	{/if}
</FormModal>

<style>
	.pair {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		align-items: end;
		gap: var(--sui-space-3);
	}
</style>

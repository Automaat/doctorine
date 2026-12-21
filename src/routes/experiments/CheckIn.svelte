<script lang="ts">
	import {
		experimentDays,
		habits,
		outcomes,
		type Experiment,
		type DiaryEntry
	} from '$lib/experiments';

	let {
		experiment,
		saving,
		save
	}: {
		experiment: Experiment;
		saving: boolean;
		save: (change: { date: string; entry: DiaryEntry }) => void;
	} = $props();

	const plan = $derived(experiment.plan);
	const days = $derived(
		experimentDays(plan)
			.filter((d) => d.date <= experiment.last_due)
			.reverse()
	);
	let selected = $state('');
	const day = $derived(days.find((d) => d.date === selected) ?? days[0]);
	const current = $derived(day && experiment.entries[day.date]);
	const secondary = $derived(plan.outcome === 'energy' ? outcomes.mood : outcomes.energy);

	function submit(event: SubmitEvent) {
		event.preventDefault();
		const data = new FormData(event.currentTarget as HTMLFormElement);
		save({
			date: day.date,
			entry: {
				score: Number(data.get('score')),
				adhered: data.get('adhered') === 'yes',
				confounder: String(data.get('confounder') ?? '').trim(),
				secondary: data.get('secondary') ? Number(data.get('secondary')) : null
			}
		});
	}
</script>

<section class="dashboard-panel space-y-3">
	<h2 class="section-title">Daily check-in</h2>
	{#if day}
		<label class="label">
			<span>{plan.previous_day ? 'Routine day (rated the following morning)' : 'Routine day'}</span>
			<select
				class="select"
				value={day.date}
				onchange={(e) => (selected = e.currentTarget.value)}
				disabled={saving}
			>
				{#each days as d}
					<option value={d.date}
						>{d.date} · {d.group}{experiment.entries[d.date] ? ' · Saved' : ''}</option
					>
				{/each}
			</select>
		</label>
		<p class="font-medium">
			{day.group} · {day.group === 'A' ? 'Follow your usual routine' : habits[plan.habit]}
		</p>
		{#key day.date + '-' + experiment.version}
			<form class="space-y-4" onsubmit={submit}>
				<fieldset>
					<legend class="mb-1 font-semibold">{outcomes[plan.outcome]} · 1 low to 10 high</legend>
					<p class="mb-3 text-sm text-surface-600">
						Rate how you feel before looking at your wearable sleep score.
					</p>
					<div class="grid grid-cols-5 gap-2">
						{#each Array.from({ length: 10 }, (_, i) => i + 1) as score}
							<label class="cursor-pointer">
								<input
									class="peer sr-only"
									type="radio"
									name="score"
									value={score}
									checked={current?.score === score}
									required
								/>
								<span
									class="flex min-h-11 items-center justify-center rounded-md border border-surface-300 font-semibold peer-checked:bg-primary-600 peer-checked:text-white peer-focus-visible:outline-2"
									>{score}</span
								>
							</label>
						{/each}
					</div>
				</fieldset>
				<fieldset>
					<legend class="font-medium">Did you follow this routine?</legend>
					<div class="flex gap-6">
						{#each [true, false] as adhered}
							<label class="flex min-h-11 items-center gap-2"
								><input
									type="radio"
									name="adhered"
									value={adhered ? 'yes' : 'no'}
									checked={current?.adhered === adhered}
									required
								/>{adhered ? 'Yes' : 'No'}</label
							>
						{/each}
					</div>
				</fieldset>
				<label class="label"
					><span>Confounder (optional)</span>
					<input
						class="input"
						type="text"
						name="confounder"
						placeholder="Travel, unusual stress…"
						maxlength="160"
						value={current?.confounder ?? ''}
					/>
				</label>
				<label class="label"
					><span>{secondary} · 1–10 (optional)</span>
					<input
						class="input"
						type="number"
						inputmode="numeric"
						name="secondary"
						min="1"
						max="10"
						value={current?.secondary ?? ''}
					/>
				</label>
				<button
					class="btn min-h-11 w-full preset-filled-primary-500"
					type="submit"
					disabled={saving}>{current ? 'Update check-in' : 'Save check-in'}</button
				>
			</form>
		{/key}
	{:else}
		<p>First check-in tomorrow morning. Today’s routine is {plan.order[0]}.</p>
	{/if}
</section>

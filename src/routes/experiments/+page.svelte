<script lang="ts">
	import { api, ApiError } from '$lib/apiClient';
	import { page } from '$app/state';
	import {
		dayOfPlan,
		experimentDays,
		habits,
		outcomes,
		type Experiment,
		type Preset
	} from '$lib/experiments';
	import { Plus } from 'lucide-svelte';
	import CheckIn from './CheckIn.svelte';
	import Results from './Results.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let experiments = $derived(data.experiments);
	let selected = $state<number | null>(null);
	const activeId = $derived(selected ?? Number(page.url.searchParams.get('id')));
	const current = $derived(experiments.find((x) => x.id === activeId) ?? experiments[0]);
	const plan = $derived(current?.plan);
	const weeks = $derived(
		plan?.order.split('').map((condition, i) => {
			const startDate = dayOfPlan(plan.start_on, i * 7);
			const active =
				!current.stopped_on &&
				!current.decision &&
				startDate <= current.today &&
				current.today <= dayOfPlan(startDate, 6);
			return { condition, startDate, active };
		})
	);
	const diary = $derived(
		plan && experimentDays(plan).map((day) => ({ ...day, entry: current.entries[day.date] }))
	);
	let creating = $state(false);
	type Catalog = { available: Preset[]; excluded: string[] };
	let catalog = $state<Catalog>();
	const presets = $derived(catalog?.available);
	let habit = $state<Preset['habit']>();
	const routine = $derived(presets?.find((p) => p.habit === habit));
	$effect(() => {
		if (!creating && current) return;
		const controller = new AbortController();
		catalog = undefined;
		habit = undefined;
		api
			.get<Catalog>('/api/experiments/presets', { signal: controller.signal })
			.then((options) => {
				if (controller.signal.aborted) return;
				catalog = options;
				habit = options.available[0]?.habit;
			})
			.catch(() => {
				if (!controller.signal.aborted) catalog = { available: [], excluded: [] };
			});
		return () => controller.abort();
	});
	let saving = $state(false);
	let stopping = $state(false);
	let error = $state('');
	let message = $state('');
	let previous = $state(true);
	const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

	function reset() {
		message = '';
		error = '';
		stopping = false;
	}

	async function save(payload: object, success: string, experiment?: Experiment) {
		if (saving) return;
		reset();
		saving = true;
		try {
			const result = await api.post<Experiment>(
				experiment ? '/api/experiments/' + experiment.id : '/api/experiments',
				experiment ? { ...payload, version: experiment.version } : payload
			);
			experiments = [result, ...experiments.filter((x) => x.id !== result.id)].sort(
				(a, b) => b.id - a.id
			);
			selected = result.id;
			creating = false;
			message = success;
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Unable to save. Check your connection.';
		} finally {
			saving = false;
		}
	}

	function start(event: SubmitEvent) {
		event.preventDefault();
		if (!routine) return;
		const form = new FormData(event.currentTarget as HTMLFormElement);
		void save(
			{
				habit: routine.habit,
				outcome: form.get('outcome'),
				threshold: Number(form.get('threshold')),
				previous_day: previous,
				time_zone: timeZone
			},
			'Plan saved. Your four weeks start today.'
		);
	}
</script>

<svelte:head><title>Habit experiments · Doctorine</title></svelte:head>
<div class="space-y-5">
	<div class="flex flex-wrap items-center justify-between gap-3">
		<h1 class="page-title">Habit experiments</h1>
		{#if current && !creating}
			<button
				class="btn min-h-11 preset-tonal-primary"
				disabled={saving}
				onclick={() => {
					reset();
					creating = true;
				}}><Plus size={16} /> New plan</button
			>
		{/if}
	</div>
	{#if error}<p role="alert" class="text-error-700">{error}</p>{/if}
	<p class="text-sm text-surface-700 empty:hidden" role="status">{message}</p>
	{#if creating || !current}
		<form class="dashboard-panel max-w-xl space-y-5" onsubmit={start}>
			<h2 class="section-title">Plan four weeks</h2>
			<p>
				Compare your usual routine (A) with one change (B). We’ll randomly assign ABBA or BAAB, one
				week at a time. Leave medication and supplement doses out of the experiment.
			</p>
			<label class="label"
				><span>Routine B</span>
				<select
					class="select"
					name="habit"
					bind:value={habit}
					disabled={!presets?.length}
					aria-describedby="routine-reason"
				>
					{#each presets ?? [] as option}
						<option value={option.habit}>{habits[option.habit]}</option>
					{/each}
				</select>
			</label>
			<p id="routine-reason" class="text-sm text-surface-700" aria-live="polite">
				{#if routine}
					{routine.reason}
				{:else if presets}
					Cannot load routines. Reload to try again.
				{:else}
					Loading routines…
				{/if}
			</p>
			{#if catalog?.excluded.length}
				<details class="text-sm text-surface-700">
					<summary class="cursor-pointer">Why some routines are hidden</summary>
					<ul class="mt-2 list-disc space-y-1 pl-5">
						{#each catalog.excluded as reason}
							<li>{reason}</li>
						{/each}
					</ul>
				</details>
			{/if}
			<label class="label"
				><span>Primary outcome · 1 low to 10 high</span>
				<select class="select" name="outcome">
					{#each Object.entries(outcomes) as [key, label]}<option value={key}>{label}</option
						>{/each}
				</select>
			</label>
			<label class="label"
				><span>Smallest useful improvement in points</span>
				<input
					class="input"
					type="number"
					inputmode="decimal"
					name="threshold"
					min="0.1"
					max="9"
					step="0.1"
					value="1"
					required
				/>
			</label>
			<label class="flex min-h-11 items-center gap-3"
				><input type="checkbox" bind:checked={previous} /> Rate the previous day’s routine the next morning</label
			>
			<p class="text-sm text-surface-600">
				The plan locks when you start. Your first check-in is {previous ? 'tomorrow' : 'today'} in
				<span class="break-all">{timeZone}</span>.
			</p>
			<div class="flex gap-2">
				<button
					class="btn min-h-11 preset-filled-primary-500"
					type="submit"
					disabled={saving || !routine}>Start experiment</button
				>
				{#if current}<button
						class="btn"
						type="button"
						disabled={saving}
						onclick={() => {
							reset();
							creating = false;
						}}>Cancel</button
					>{/if}
			</div>
		</form>
	{:else}
		{#if experiments.length > 1}
			<label class="label"
				><span>Experiment</span>
				<select
					class="select"
					value={current.id}
					disabled={saving}
					onchange={(e) => {
						reset();
						selected = Number(e.currentTarget.value);
					}}
				>
					{#each experiments as x}
						<option value={x.id}
							>#{x.id} · {x.plan.start_on} · {habits[x.plan.habit]} · {outcomes[
								x.plan.outcome
							]}</option
						>
					{/each}
				</select></label
			>
		{/if}
		<section class="dashboard-panel space-y-3">
			<h2 class="section-title">{habits[plan.habit]}</h2>
			<p class="text-sm">{outcomes[plan.outcome]} · Target +{plan.threshold} · {plan.time_zone}</p>
			<div class="grid grid-cols-4 gap-1">
				{#each weeks as { condition, startDate, active }, i}
					<div
						class="rounded-md py-2 text-center {active
							? 'bg-primary-600 text-white'
							: 'bg-surface-100'}"
					>
						<div class="text-xs">Week {i + 1}</div>
						<div class="font-bold">{condition}</div>
						<div class="text-xs">{startDate.slice(5)}</div>
					</div>
				{/each}
			</div>
			<p class="text-sm">A · Usual routine &nbsp; B · New habit</p>
		</section>
		<div class="grid items-start gap-5 lg:grid-cols-2">
			<div class="space-y-4">
				{#if !current.decision && !current.stopped_on}
					{#key current.id}
						<CheckIn
							experiment={current}
							{saving}
							save={(change) => save(change, 'Check-in saved.', current)}
						/>
					{/key}
				{/if}
				{#if current.stopped_on}<p>Stopped early on {current.stopped_on}.</p>{/if}
				{#if !current.stopped_on && !current.complete}
					{#if stopping}
						<p>Stopping now locks the diary and leaves the results without a conclusion.</p>
						<button
							class="btn min-h-11 preset-filled-error-500"
							disabled={saving}
							onclick={() => save({ stop: true }, 'Experiment stopped.', current)}
							>Confirm stop</button
						>
						<button class="btn min-h-11" onclick={() => (stopping = false)}>Cancel</button>
					{:else}
						<button class="btn min-h-11" disabled={saving} onclick={() => (stopping = true)}
							>Stop early</button
						>
					{/if}
				{/if}
			</div>
			<div class="space-y-4">
				<Results experiment={current} />
				{#if current.decision}
					<p class="dashboard-panel">
						Your decision · <strong class="capitalize">{current.decision}</strong>
					</p>
				{:else if current.stopped_on || current.complete}
					<form
						class="dashboard-panel space-y-3"
						onsubmit={(e) => {
							e.preventDefault();
							void save(
								{ decision: new FormData(e.currentTarget).get('decision') },
								'Decision saved.',
								current
							);
						}}
					>
						<label class="label"
							><span>Your final decision</span>
							<select class="select" name="decision" required>
								<option value="">Choose one</option><option value="keep">Keep</option><option
									value="drop">Drop</option
								><option value="repeat">Repeat</option>
							</select>
						</label>
						<p class="text-sm">Saving a decision locks your diary.</p>
						<button class="btn min-h-11 preset-filled-primary-500" disabled={saving} type="submit"
							>Save decision</button
						>
					</form>
				{/if}
			</div>
		</div>
		<details class="dashboard-panel">
			<summary class="cursor-pointer font-semibold"
				>Diary · {Object.keys(current.entries).length} of 28 days</summary
			>
			{#each diary as { date, group, entry }}
				<div class="break-words border-b border-surface-100 py-3 text-sm">
					<strong>{date} · {group}</strong> · {entry
						? outcomes[plan.outcome] + ' ' + entry.score
						: 'No entry'}
					{#if entry}
						<p>
							{entry.adhered ? 'Followed' : 'Missed'}{entry.confounder
								? ' · ' + entry.confounder
								: ''}
						</p>
						{#if entry.secondary}<p>
								{plan.outcome === 'energy' ? outcomes.mood : outcomes.energy}
								{entry.secondary}
							</p>{/if}
					{/if}
				</div>
			{/each}
		</details>
	{/if}
</div>

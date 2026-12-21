<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { getLocalTimeZone, parseDate } from '@internationalized/date';
	import { api, ApiError } from '$lib/apiClient';
	import { localTime, mean, pressureInput, sourceName, type PressureReading } from '$lib/pressure';
	import { tick } from 'svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const summary = $derived(data.history.summary);
	let editing = $state<PressureReading>();
	let pending = $state(false);
	let error = $state('');
	let message = $state('');
	let periodError = $state('');
	let formKey = $state(0);
	let firstField = $state<HTMLInputElement>();

	async function edit(row?: PressureReading) {
		editing = row;
		formKey++;
		error = message = '';
		await tick();
		firstField?.focus();
	}

	async function change(action: () => Promise<unknown>, success: string) {
		if (pending) return;
		pending = true;
		error = message = '';
		try {
			await action();
			editing = undefined;
			formKey++;
			message = success;
			await invalidateAll();
		} catch (e) {
			error = message
				? 'Reload to see the updated history.'
				: e instanceof ApiError
					? e.message
					: 'Unable to save changes.';
		} finally {
			pending = false;
		}
	}

	function save(event: SubmitEvent) {
		event.preventDefault();
		const form = new FormData(event.currentTarget as HTMLFormElement);
		let input;
		try {
			input = pressureInput(form, editing);
		} catch {
			error = 'Choose a valid, unambiguous local time.';
			return;
		}
		const path = '/api/blood-pressure';
		const day = String(form.get('time')).slice(0, 10);
		const outside = day < data.from || day > data.to;
		void change(
			() => (editing ? api.patch(path + '/' + editing.group_id, input) : api.post(path, input)),
			outside ? 'Reading saved outside the selected dates.' : 'Reading saved.'
		);
	}

	function remove(row: PressureReading) {
		if (window.confirm('Delete the reading from ' + localTime(row).replace('T', ' ') + '?')) {
			void change(() => api.del('/api/blood-pressure/' + row.group_id), 'Reading deleted.');
		}
	}

	function checkPeriod(event: SubmitEvent) {
		const form = new FormData(event.currentTarget as HTMLFormElement);
		const from = parseDate(String(form.get('from')));
		const to = parseDate(String(form.get('to')));
		periodError = '';
		if (to.compare(from) < 0 || to.compare(from.add({ days: 30 })) > 0) {
			periodError = 'Choose a range of 1 to 31 days.';
			event.preventDefault();
		}
	}
</script>

<svelte:head><title>Blood pressure · Doctorine</title></svelte:head>

<section class="space-y-6">
	<h1 class="page-title">Blood pressure</h1>
	{#key formKey}
		<form class="dashboard-panel space-y-4" method="POST" onsubmit={save}>
			<h2 class="section-title">{editing ? 'Edit reading' : 'Manual reading'}</h2>
			<fieldset disabled={pending} class="grid gap-4 sm:grid-cols-3">
				<label class="label"
					>Systolic (mmHg)
					<input
						class="input"
						type="number"
						step="any"
						min="0.01"
						max="999.99"
						name="systolic"
						value={editing?.systolic}
						bind:this={firstField}
						required
					/>
				</label>
				<label class="label"
					>Diastolic (mmHg)
					<input
						class="input"
						type="number"
						step="any"
						min="0.01"
						max="999.99"
						name="diastolic"
						value={editing?.diastolic}
						required
					/>
				</label>
				<label class="label"
					>Pulse (bpm, optional)
					<input
						class="input"
						type="number"
						step="any"
						min="0.01"
						max="999.99"
						name="pulse"
						value={editing?.pulse ?? undefined}
					/>
				</label>
				<label class="label sm:col-span-2"
					>Time ({editing?.timezone ?? getLocalTimeZone()})
					<input
						class="input"
						type="datetime-local"
						step="1"
						name="time"
						value={localTime(editing)}
						required
					/>
				</label>
				<label class="label"
					>Session (optional)
					<input
						class="input"
						type="text"
						name="session"
						maxlength="64"
						value={editing?.session_id ?? ''}
					/>
				</label>
			</fieldset>
			<p class="text-sm text-surface-700">
				Use the same session name for related readings, including after midnight. Use a new name for
				each session.
			</p>
			<div class="flex gap-2">
				<button class="btn preset-filled-primary-500" type="submit" disabled={pending}
					>{editing ? 'Save changes' : 'Add reading'}</button
				>
				{#if editing}
					<button class="btn preset-tonal" type="button" disabled={pending} onclick={() => edit()}
						>Cancel</button
					>
				{/if}
			</div>
			{#if error}<p role="alert" class="text-error-700">{error}</p>{/if}
			{#if message}<p role="status">{message}</p>{/if}
		</form>
	{/key}

	<section class="dashboard-panel space-y-4">
		<h2 class="section-title">Period summary</h2>
		<form class="flex flex-wrap items-end gap-3" method="GET" onsubmit={checkPeriod}>
			<label class="label"
				>From<input class="input" type="date" name="from" value={data.from} required /></label
			>
			<label class="label"
				>To<input class="input" type="date" name="to" value={data.to} required /></label
			>
			<button type="submit" disabled={pending} class="btn preset-tonal-primary">Show history</button
			>
		</form>
		{#if periodError}<p role="alert" class="text-error-700">{periodError}</p>{/if}
		<dl class="grid gap-3 sm:grid-cols-3">
			<div>
				<dt>Average pressure</dt>
				<dd class="text-lg font-semibold">{mean(summary)}</dd>
			</div>
			<div>
				<dt>Readings included</dt>
				<dd class="text-lg font-semibold">{summary.count}</dd>
			</div>
			<div>
				<dt>Coverage</dt>
				<dd class="text-lg font-semibold">{summary.days} of {summary.period_days} days</dd>
			</div>
		</dl>
		<p class="text-sm text-surface-700">
			The period average counts each individual pair once from the highest-priority source per day.
			Manual readings take priority. Device averages are shown only in history.
		</p>
	</section>

	{#if data.history.sessions.length}
		<section class="dashboard-panel space-y-3">
			<h2 class="section-title">Session averages</h2>
			<p class="text-sm text-surface-700">
				Each session uses all its individual readings within the selected dates, separately for each
				source and profile.
			</p>
			{#each data.history.sessions as session}
				<div class="flex flex-wrap justify-between gap-2 border-t border-surface-200 pt-3">
					<div class="break-all"><strong>{session.session_id}</strong> · {sourceName(session)}</div>
					<span
						>{session.count}
						{session.count === 1 ? 'reading' : 'readings'} · {session.days}
						{session.days === 1 ? 'day' : 'days'}</span
					>
					<strong>{mean(session)}</strong>
				</div>
			{/each}
		</section>
	{/if}

	<section class="space-y-3">
		<h2 class="section-title">Reading history</h2>
		<div class="table-cards overflow-x-auto rounded-md border border-surface-200 bg-white">
			<table class="data-table">
				<thead>
					<tr>
						<th>Local time</th>
						<th>Pressure</th>
						<th>Pulse</th>
						<th>Source / session</th>
						<th>Period average</th>
						<th>Actions</th>
					</tr>
				</thead>
				<tbody>
					{#each data.history.readings as row}
						<tr>
							<td data-label="Local time"
								>{localTime(row).replace('T', ' ')}
								<div class="text-xs">{row.timezone}</div></td
							>
							<td data-label="Pressure" class="font-semibold"
								>{row.systolic} / {row.diastolic} mmHg</td
							>
							<td data-label="Pulse">{row.pulse === null ? '—' : row.pulse + ' bpm'}</td>
							<td data-label="Source / session" class="break-all"
								>{sourceName(row)}
								<div>{row.session_id || '—'}</div></td
							>
							<td data-label="Period average"
								>{row.device_average
									? 'Device average'
									: row.included
										? 'Included'
										: 'Lower priority'}</td
							>
							<td data-label="Actions">
								{#if row.source_id === 'manual'}
									<button
										class="btn btn-sm preset-tonal-primary"
										type="button"
										disabled={pending}
										onclick={() => edit(row)}>Edit</button
									>
									<button
										class="btn btn-sm preset-tonal-error-500"
										type="button"
										disabled={pending || !!editing}
										onclick={() => remove(row)}>Delete</button
									>
								{:else}
									Imported
								{/if}
							</td>
						</tr>
					{:else}
						<tr><td colspan="6">No complete readings in this period.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
</section>

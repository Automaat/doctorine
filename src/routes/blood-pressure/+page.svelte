<script lang="ts">
	import { Button, FormError, PageHeader, Section, TextInput } from '@smykla-skalski/sui';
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
	let firstField = $state<HTMLInputElement | null>(null);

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
	<PageHeader title="Blood pressure" />
	{#key formKey}
		<form class="panel space-y-4" method="POST" onsubmit={save}>
			<h2 class="section-title">{editing ? 'Edit reading' : 'Manual reading'}</h2>
			<fieldset disabled={pending} class="grid gap-4 sm:grid-cols-3">
				<label class="field-label"
					>Systolic (mmHg)
					<TextInput
						type="number"
						step="any"
						min="0.01"
						max="999.99"
						name="systolic"
						value={editing?.systolic}
						bind:element={firstField}
						required
					/>
				</label>
				<label class="field-label"
					>Diastolic (mmHg)
					<TextInput
						type="number"
						step="any"
						min="0.01"
						max="999.99"
						name="diastolic"
						value={editing?.diastolic}
						required
					/>
				</label>
				<label class="field-label"
					>Pulse (bpm, optional)
					<TextInput
						type="number"
						step="any"
						min="0.01"
						max="999.99"
						name="pulse"
						value={editing?.pulse ?? undefined}
					/>
				</label>
				<label class="field-label sm:col-span-2"
					>Time ({editing?.timezone ?? getLocalTimeZone()})
					<input
						class="native-field"
						type="datetime-local"
						step="1"
						name="time"
						value={localTime(editing)}
						required
					/>
				</label>
				<label class="field-label"
					>Session (optional)
					<TextInput type="text" name="session" maxlength={64} value={editing?.session_id ?? ''} />
				</label>
			</fieldset>
			<p class="text-sm text-secondary">
				Use the same session name for related readings, including after midnight. Use a new name for
				each session.
			</p>
			<div class="flex gap-2">
				<Button type="submit" disabled={pending} tone="signal"
					>{editing ? 'Save changes' : 'Add reading'}</Button
				>
				{#if editing}
					<Button type="button" disabled={pending} onclick={() => edit()}>Cancel</Button>
				{/if}
			</div>
			{#if error}<FormError message={error} />{/if}
			{#if message}<p role="status">{message}</p>{/if}
		</form>
	{/key}

	<Section title="Period summary"
		><div class="space-y-4">
			<form class="flex flex-wrap items-end gap-3" method="GET" onsubmit={checkPeriod}>
				<label class="field-label"
					>From<input
						class="native-field"
						type="date"
						name="from"
						value={data.from}
						required
					/></label
				>
				<label class="field-label"
					>To<input class="native-field" type="date" name="to" value={data.to} required /></label
				>
				<Button type="submit" disabled={pending}>Show history</Button>
			</form>
			{#if periodError}<FormError message={periodError} />{/if}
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
			<p class="text-sm text-secondary">
				The period average counts each individual pair once from the highest-priority source per
				day. Manual readings take priority. Device averages are shown only in history.
			</p>
		</div></Section
	>

	{#if data.history.sessions.length}
		<Section title="Session averages"
			><div class="space-y-3">
				<p class="text-sm text-secondary">
					Each session uses all its individual readings within the selected dates, separately for
					each source and profile.
				</p>
				{#each data.history.sessions as session}
					<div class="flex flex-wrap justify-between gap-2 border-t border-line pt-3">
						<div class="break-all">
							<strong>{session.session_id}</strong> · {sourceName(session)}
						</div>
						<span
							>{session.count}
							{session.count === 1 ? 'reading' : 'readings'} · {session.days}
							{session.days === 1 ? 'day' : 'days'}</span
						>
						<strong>{mean(session)}</strong>
					</div>
				{/each}
			</div></Section
		>
	{/if}

	<Section title="Reading history"
		><div class="space-y-3">
			<div class="table-cards overflow-x-auto rounded-md border border-line bg-surface">
				<table class="data-table wrap-break-word">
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
								<td data-label="Source / session"
									>{sourceName(row)}
									<div class="wrap-anywhere">{row.session_id || '—'}</div></td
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
										<Button type="button" disabled={pending} onclick={() => edit(row)}>Edit</Button>
										<Button
											type="button"
											class="min-w-max"
											disabled={pending || !!editing}
											onclick={() => remove(row)}
											tone="stop-quiet">Delete</Button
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
		</div></Section
	>
</section>

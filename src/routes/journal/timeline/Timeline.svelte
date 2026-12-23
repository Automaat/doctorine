<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, Section, FormError } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { localTime, type Consent } from '../journal';
	import { coverage, type Period, type Report, shiftDay } from './timeline';
	import PeriodEditor from './PeriodEditor.svelte';
	import DayCard from './DayCard.svelte';

	let { account, initial = '' }: { account: number; initial?: string } = $props();
	let from = $state('');
	let active = $state(false);
	let report = $state<Report>();
	let draft = $state<Period>();
	let busy = $state(true);
	let error = $state('');
	let notice = $state('');

	onMount(() => {
		const today = localTime(new Date()).slice(0, 10);
		void load(shiftDay(initial, 0) || shiftDay(today, -6));
	});
	async function load(day: string) {
		if (!day) return;
		busy = true;
		error = '';
		report = undefined;
		from = day;
		try {
			const consents = await api.get<Consent[]>('/api/consents');
			active = consents.some(
				(c) => c.source === 'doctorine' && c.purpose === 'journal' && c.granted
			);
			report = await api.get<Report>('/api/journal/timeline', {
				query: { from, to: shiftDay(from, 6) || '9999-12-31' }
			});
		} catch {
			error = 'Timeline unavailable. Reload to try again.';
		} finally {
			busy = false;
		}
	}
	function afterReturn(period: Period) {
		return period.confirmed && period.ended_at ? shiftDay(period.ended_at.slice(0, 10), 1) : '';
	}
	function start(period?: Period) {
		const today = localTime(new Date()).slice(0, 10);
		const day = report?.days.some((d) => d.day === today) ? today : from;
		draft = period ?? {
			source: 'doctorine',
			kind: 'context',
			context: 'workday',
			revision: 0,
			client_id: crypto.randomUUID(),
			observed_at: localTime(new Date(day + 'T12:00:00'))
		};
		error = '';
		notice = '';
	}
	async function save(period: Period, withdraw = false) {
		if (
			withdraw &&
			!window.confirm('Withdraw this period? Earlier versions remain in history and export.')
		)
			return;
		busy = true;
		error = '';
		notice = '';
		const revision = period.revision + 1;
		const entry = withdraw
			? { source: period.source, client_id: period.client_id, withdrawn: true, revision }
			: { ...period, day: undefined, revision };
		try {
			await api.post('/api/journal', { account_id: account, entry });
			draft = undefined;
			notice = withdraw ? 'Period withdrawn.' : 'Period saved.';
			await load(withdraw ? from : period.observed_at.slice(0, 10));
		} catch (e) {
			if (e instanceof ApiError && e.status === 400)
				error = 'Check dates, times and UTC offsets. End must follow start.';
			else if (e instanceof ApiError && e.status === 403)
				error = 'Journal access is off. Review consent settings.';
			else if (e instanceof ApiError && e.status === 409)
				error = 'This period changed. Reload before correcting it.';
			else error = 'Change unconfirmed. Reload to check the current periods.';
			busy = false;
		}
	}
</script>

{#if draft}
	<PeriodEditor
		initial={draft}
		{busy}
		{save}
		cancel={() => {
			draft = undefined;
			error = '';
		}}
	/>
{:else}
	<div class="flex flex-wrap gap-3 items-end">
		<Button disabled={busy || !shiftDay(from, -7)} onclick={() => load(shiftDay(from, -7))}
			>Previous week</Button
		>
		<label class="field-label"
			>Week starting
			<input
				class="native-field"
				type="date"
				min="0001-01-01"
				max="9999-12-31"
				required
				value={from}
				disabled={busy}
				onblur={(e) => {
					if (e.currentTarget.validity.valid && e.currentTarget.value !== from)
						void load(e.currentTarget.value);
					else e.currentTarget.value = from;
				}}
			/></label
		>
		<Button disabled={busy || !shiftDay(from, 7)} onclick={() => load(shiftDay(from, 7))}
			>Next week</Button
		>
		<Button disabled={busy} onclick={() => load(from)}>Reload</Button>
	</div>
{/if}
{#if error}<FormError message={error} />{/if}
{#if notice}<p role="status">{notice}</p>{/if}
{#if busy}<p role="status">Updating timeline…</p>{/if}
{#if report}
	<Section title="Manual periods">
		<div class="space-y-3">
			<p class="text-sm text-secondary">
				Your labels take priority. Add separate periods for overlapping schedules and presence.
				Return dates include the day you arrive.
			</p>
			{#if active}
				{#if !draft}<Button tone="signal" disabled={busy} onclick={() => start()}>Add period</Button
					>{/if}
			{:else}<p>Grant Doctorine journal access to add or correct periods.</p>{/if}
			{#each report.periods as p}
				<div class="flex flex-wrap items-center justify-between gap-2 border-b border-line pb-3">
					<div>
						<strong class="capitalize">{p.context}</strong>{p.confirmed ? ' · Confirmed' : ''} · Version
						{p.revision}
						<p class="text-sm">
							{p.observed_at.replace('T', ' ')}{p.ended_at
								? ' → ' + p.ended_at.replace('T', ' ')
								: p.confirmed
									? ' → Return unknown'
									: ' · One day'}
						</p>
					</div>
					<div class="flex flex-wrap gap-2">
						{#if afterReturn(p)}
							<Button disabled={busy || !!draft} onclick={() => load(afterReturn(p))}
								>Week after return</Button
							>
						{/if}
						<Button disabled={busy || !!draft || !active} onclick={() => start(p)}>Correct</Button>
						<Button disabled={busy || !!draft} onclick={() => save(p, true)}>Withdraw</Button>
					</div>
				</div>
			{:else}<p>No periods in this week or recent returns.</p>{/each}
		</div>
	</Section>
	<Section title="Local days">
		<p class="mb-3 text-sm text-secondary">
			Sleep follows wake time and activity follows start time. Review the first seven days after
			each return. Coverage counts days with a recorded value.
		</p>
		<ul class="mb-4 flex flex-wrap gap-x-4 gap-y-1 text-sm">
			{#each coverage(report.days) as [label, count]}
				<li>{label} <strong>{count}/{report.days.length}</strong></li>
			{/each}
		</ul>
		<ol class="space-y-3">
			{#each report.days as day}<li><DayCard {day} /></li>{/each}
		</ol>
	</Section>
{/if}

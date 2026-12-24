<script lang="ts">
	import { Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import {
		observedPhotography,
		photographyDuration,
		previousDay,
		type PhotographyDay
	} from './photography';
	import type { Entry } from '../routes/journal/journal';

	let { day, account, granted }: { day: string; account: number; granted: boolean } = $props();

	async function load(selected: string, signal: AbortSignal) {
		const [totals, sessions] = await Promise.allSettled([
			api.get<PhotographyDay[]>('/api/sync/aggregates', {
				query: { family: 'photography', from: selected, to: selected },
				signal
			}),
			api.get<Entry[]>('/api/journal', {
				query: { from: previousDay(selected), to: selected, history: 'false' },
				signal
			})
		]);
		const record =
			totals.status === 'fulfilled'
				? totals.value.find((row) => row.day === selected && row.family === 'photography')
				: undefined;
		const observed =
			sessions.status === 'fulfilled' ? observedPhotography(selected, sessions.value) : undefined;
		let status = 'No totals saved';
		if (totals.status === 'rejected') status = 'Totals unavailable';
		else if (record?.withdrawn) status = 'Totals withdrawn';
		else if (record?.values)
			status = record.coverage === 'partial' ? 'Partial coverage' : 'Complete coverage';
		return {
			status,
			observed,
			values: record?.withdrawn ? undefined : record?.values,
			missingSessions: sessions.status === 'rejected'
		};
	}

	let summary = $state<Awaited<ReturnType<typeof load>>>();
	const values = $derived(summary?.values);
	$effect(() => {
		const controller = new AbortController();
		summary = undefined;
		if (account > 0)
			void load(day, controller.signal).then((value) => {
				if (!controller.signal.aborted) summary = value;
			});
		return () => controller.abort();
	});
</script>

<Section title="Photography">
	<div class="space-y-3 text-sm">
		{#if !granted}<p>Lightroom access is off. Saved history remains available.</p>{/if}
		{#if summary}
			<p class="text-secondary">
				Lightroom Classic · {day} · {summary.status}
			</p>
			{#if values || summary.observed !== undefined}
				<dl class="grid grid-cols-2 gap-3 sm:grid-cols-3">
					<div>
						<dt>Captures</dt>
						<dd>{values?.captures ?? 'Unknown'}</dd>
					</div>
					<div>
						<dt>Imports</dt>
						<dd>{values?.imports ?? 'Unknown'}</dd>
					</div>
					<div>
						<dt>Last edits</dt>
						<dd>{values?.edits ?? 'Unknown'}</dd>
					</div>
					<div>
						<dt>Observed{summary.observed !== undefined ? ' in Journal' : ''}</dt>
						<dd>{photographyDuration(summary.observed ?? values?.observed_seconds)}</dd>
					</div>
					<div>
						<dt>Inferred from captures</dt>
						<dd>{photographyDuration(values?.inferred_seconds)}</dd>
					</div>
				</dl>
			{/if}
			{#if summary.missingSessions}<p>Journal sessions unavailable.</p>{/if}
			<p class="text-secondary">
				For observed time, log a timed Hobby entry named Photography or Fotografia. Overlapping
				entries count once. Capture gaps up to 15 minutes are estimates. Keep estimates, observed
				time and work editing time separate.
			</p>
		{:else}
			<p role="status">Loading photography…</p>
		{/if}
	</div>
</Section>

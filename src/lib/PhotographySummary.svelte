<script lang="ts">
	import { Disclosure, FactList, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';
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
		let status = tr('Brak danych z Lightrooma', 'No Lightroom totals for this day');
		if (totals.status === 'rejected')
			status = tr('Nie udało się wczytać danych z Lightrooma', 'Lightroom totals could not load');
		else if (record?.withdrawn)
			status = tr('Dane z tego dnia są wycofane', 'Totals for this day are withdrawn');
		else if (record?.values)
			status =
				record.coverage === 'partial'
					? tr('Zapisano tylko część dnia', 'Only part of the day was recorded')
					: '';
		return {
			status,
			observed,
			values: record?.withdrawn ? undefined : record?.values,
			missingSessions: sessions.status === 'rejected'
		};
	}

	let summary = $state<Awaited<ReturnType<typeof load>>>();
	const values = $derived(summary?.values);
	const amount = (value?: number) => (value === undefined ? null : formatNumber(value));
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

<Section
	title={tr('Fotografia', 'Photography')}
	description={granted
		? undefined
		: tr('Lightroom jest wyłączony, historia zostaje', 'Lightroom is off, its history stays')}
>
	{#if summary}
		{#if values || summary.observed !== undefined}
			<FactList
				missingLabel={tr('brak danych', 'no data')}
				facts={[
					{ label: tr('Zdjęcia', 'Photos'), value: amount(values?.captures) },
					{ label: tr('Importy', 'Imports'), value: amount(values?.imports) },
					{ label: tr('Ostatnie edycje', 'Last edits'), value: amount(values?.edits) },
					{
						label:
							summary.observed === undefined
								? tr('Czas zmierzony', 'Measured time')
								: tr('Czas z dziennika', 'Time from the journal'),
						value: photographyDuration(summary.observed ?? values?.observed_seconds)
					},
					{
						label: tr('Czas szacowany ze zdjęć', 'Time estimated from photos'),
						value: photographyDuration(values?.inferred_seconds)
					}
				]}
			/>
		{/if}
		{#if summary.status}<p class="mt-3 text-sm text-secondary">{summary.status}</p>{/if}
		{#if summary.missingSessions}
			<p class="mt-3 text-sm text-secondary">
				{tr('Nie udało się wczytać wpisów o hobby', 'Hobby entries could not load')}
			</p>
		{/if}
		{#if values || summary.observed !== undefined}
			<div class="mt-3">
				<Disclosure summary={tr('Jak to liczymy', 'How we count')}>
					<p class="max-w-prose text-sm text-secondary">
						{tr(
							'Czas z dziennika to wpisy Hobby o nazwie „Fotografia” z podanym czasem trwania. Nakładające się wpisy liczymy raz. Czas szacowany łączy zdjęcia zrobione w odstępie do 15 minut. Tych czasów się nie sumuje.',
							'Time from the journal comes from Hobby entries named “Photography” with a duration. Overlapping entries count once. Estimated time joins photos taken up to 15 minutes apart. Never add these times together.'
						)}
					</p>
				</Disclosure>
			</div>
		{/if}
	{:else}
		<p role="status" class="text-secondary">{tr('Wczytuję…', 'Loading…')}</p>
	{/if}
</Section>

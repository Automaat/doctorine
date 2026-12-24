<script lang="ts">
	import { Button, Disclosure, FormError, Link, Section } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { formatDate, formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { groupName, markerGroup, markerGroups } from '$lib/markers';
	import { serverText } from '$lib/serverText';
	import { testName } from '$lib/testOrders';
	import Page from '$lib/ui/Page.svelte';

	type Result = {
		id: number;
		exam_id: number;
		date: string;
		document_id?: number;
		page?: number;
		text: string;
		number?: number;
		prefix: string;
		unit: string;
	};

	type Event = {
		id: number;
		revision: number;
		name: string;
		kind: string;
		effective_on: string | null;
		recorded_on: string;
	};

	type Answer = {
		message: string;
		keys?: string[];
		results?: Result[];
		events?: Event[];
	};

	type Question = 'tests' | 'latest' | 'trend' | 'events';

	let keys = $state<string[]>([]);
	let testKey = $state('');
	let answer = $state<Answer>();
	let busy = $state(false);
	let error = $state('');
	let asked = $state<Question>('tests');

	const groups = $derived(
		markerGroups
			.map((group) => ({
				group,
				keys: keys
					.filter((key) => markerGroup(key) === group)
					.sort((left, right) => testName(left).localeCompare(testName(right), 'pl'))
			}))
			.filter((group) => group.keys.length)
	);
	const aboutMarker = $derived(asked === 'latest' || asked === 'trend');
	const heading = $derived(
		aboutMarker
			? testName(testKey)
			: asked === 'events'
				? tr('Historia leczenia', 'Treatment history')
				: tr('Wyniki badań', 'Lab results')
	);

	function figure({ number, prefix, unit }: Result): string {
		const value = formatNumber(number ?? 0, { maximumFractionDigits: 6 });
		return `${prefix}${value} ${unit}`.trim();
	}

	/** True when the record's own words say more than the number beside them. */
	function differs({ number, prefix, text }: Result): boolean {
		if (number === undefined || !text) return false;
		return text.replace(/\s/g, '').replace(',', '.') !== `${prefix}${number}`;
	}

	function kindName(kind: string): string {
		const names: Record<string, string> = {
			start: tr('Rozpoczęcie', 'Start'),
			change: tr('Zmiana', 'Change'),
			stop: tr('Zakończenie', 'Stop')
		};
		return names[kind] ?? kind;
	}

	async function ask(question: Question) {
		busy = true;
		answer = undefined;
		error = '';
		const usesTest = question === 'latest' || question === 'trend';
		asked = question;
		if (!usesTest) {
			keys = [];
			testKey = '';
		}
		try {
			const response = await api.post<Answer>('/api/history/query', {
				question,
				test_key: usesTest ? testKey : undefined
			});
			if (response.keys?.length) {
				keys = response.keys;
				testKey = groups[0].keys[0];
			} else {
				answer = response;
			}
		} catch (e) {
			keys = [];
			testKey = '';
			error =
				e instanceof ApiError && e.status === 403
					? tr(
							'Nie można potwierdzić, że wyniki należą do tego konta',
							'Result ownership cannot be verified for this account'
						)
					: tr(
							'Nie udało się wczytać historii. Spróbuj ponownie.',
							'History unavailable. Please try again.'
						);
		} finally {
			busy = false;
		}
	}
</script>

<Page
	title={tr('Zapytaj o historię', 'Ask about your history')}
	description={tr(
		'Odpowiedzi pochodzą tylko z Twoich zapisów. To nie diagnoza ani zalecenie.',
		'Answers come only from your records. They are not a diagnosis or advice.'
	)}
>
	<fieldset disabled={busy}>
		<legend class="sr-only">{tr('Wybierz pytanie', 'Choose a question')}</legend>
		<div class="flex flex-wrap gap-2">
			<Button onclick={() => ask('tests')} tone={keys.length ? 'default' : 'signal'}
				>{tr('Zapytaj o wynik', 'Ask about a result')}</Button
			>
			<Button onclick={() => ask('events')}
				>{tr('Co ostatnio zmieniło się w leczeniu?', 'What changed in my treatment?')}</Button
			>
		</div>
		{#if keys.length}
			<label class="field-label marker">
				<span>{tr('Wskaźnik', 'Marker')}</span>
				<select class="native-field" bind:value={testKey} onchange={() => (answer = undefined)}>
					{#each groups as { group, keys: members } (group)}
						<optgroup label={groupName(group)}>
							{#each members as key (key)}<option value={key}>{testName(key)}</option>{/each}
						</optgroup>
					{/each}
				</select>
			</label>
			<div class="flex flex-wrap gap-2">
				<Button onclick={() => ask('latest')} tone="signal"
					>{tr('Jaki był ostatni wynik?', 'What was my latest result?')}</Button
				>
				<Button onclick={() => ask('trend')}
					>{tr(
						'Czym różnią się dwa ostatnie wyniki?',
						'How did the last two results compare?'
					)}</Button
				>
			</div>
		{/if}
	</fieldset>

	<div class="answer wrap-anywhere" aria-live="polite">
		{#if error}<FormError message={error} />{/if}
		{#if busy}
			<p class="text-secondary">{tr('Sprawdzam zapisy…', 'Checking records…')}</p>
		{:else if answer}
			<Section title={heading}>
				<p>{serverText(answer.message)}</p>
				{#if answer.results?.length}
					<ul role="list" class="rows">
						{#each answer.results as result (result.id)}
							<li>
								<p class="value">
									{#if result.number !== undefined}
										{figure(result)}
									{:else}
										<bdi>{result.text || tr('Brak wartości', 'Value missing')}</bdi>
										<bdi>{result.unit}</bdi>
									{/if}
								</p>
								{#if differs(result)}
									<p class="text-sm">
										{tr('W badaniu zapisano:', 'Recorded text:')} <bdi>{result.text}</bdi>
									</p>
								{/if}
								<p class="source">
									<Link href={`/examinations/${result.exam_id}`}
										>{tr('Badanie z', 'Exam of')} {formatDate(result.date)}</Link
									>
									{#if result.page && result.document_id}
										<Link href={`/api/documents/${result.document_id}/download`}
											>PDF, {tr('strona', 'page')} {result.page}</Link
										>
									{:else if result.page}
										<span
											>{tr(
												`Usunięty PDF, strona ${result.page}`,
												`Removed PDF, page ${result.page}`
											)}</span
										>
									{/if}
								</p>
							</li>
						{/each}
					</ul>
				{/if}
				{#if aboutMarker && answer.results?.length}
					<p class="mt-3">
						<Link href={`/results/${testKey}`}
							>{tr('Zobacz całą historię wskaźnika', 'See the full marker history')}</Link
						>
					</p>
				{/if}
				{#if answer.events?.length}
					<ul role="list" class="rows">
						{#each answer.events as event (event.id)}
							<li>
								<p><strong>{kindName(event.kind)}:</strong> <bdi>{event.name}</bdi></p>
								<p class="source">
									<span
										>{event.effective_on
											? formatDate(event.effective_on)
											: tr('Data nieznana', 'Date unknown')}</span
									>
									<span
										>{event.revision > 1
											? tr('poprawiono', 'corrected')
											: tr('zapisano', 'recorded')}
										{formatDate(event.recorded_on)}</span
									>
									<Link href={`/treatments#event-${event.id}`}
										>{tr('Zobacz w historii leczenia', 'Open in treatment history')}</Link
									>
								</p>
							</li>
						{/each}
					</ul>
				{/if}
			</Section>
		{/if}
	</div>

	<Disclosure summary={tr('Jak to działa', 'How this works')}>
		<div class="grid max-w-prose gap-3 text-sm">
			<p>
				{tr(
					'Pytania są stałe, a odpowiedzi składa Twój serwer Doctorine z zapisanych danych. Nie bierze w tym udziału żaden zewnętrzny model AI.',
					'The questions are fixed and your Doctorine server answers them from saved records. No external model is used.'
				)}
			</p>
			<p>
				{tr(
					'Ta strona nie stawia diagnoz, nie zaleca leczenia ani dawek i nie ocenia nagłych przypadków.',
					'This page cannot diagnose, recommend treatment or doses, or make emergency decisions.'
				)}
			</p>
		</div>
	</Disclosure>
</Page>

<style>
	fieldset {
		display: grid;
		gap: var(--sui-space-4);
		min-inline-size: 0;
	}
	.marker {
		max-inline-size: 28rem;
	}
	.answer:not(:empty) {
		margin-block: var(--sui-rhythm-section-gap);
	}
	.rows {
		margin-block-start: var(--sui-space-2);
	}
	.rows li {
		display: grid;
		gap: var(--sui-space-1);
		padding-block: var(--sui-space-3);
	}
	.rows li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.value {
		font-size: 1.5rem;
		font-weight: 700;
		line-height: 2rem;
		letter-spacing: -0.01em;
		font-variant-numeric: tabular-nums;
	}
	.source {
		display: flex;
		flex-wrap: wrap;
		gap: var(--sui-space-1) var(--sui-space-4);
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
	}
</style>

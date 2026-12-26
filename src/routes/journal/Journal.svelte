<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import {
		ActionMenu,
		Button,
		ConfirmDialog,
		Disclosure,
		EmptyState,
		ErrorState,
		FormError,
		IconButton,
		Link,
		Section,
		Skeleton,
		TextInput,
		toast
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { formatDate, relativeDay } from '$lib/format';
	import { localeTag, tr } from '$lib/i18n';
	import PhotographySummary from '$lib/PhotographySummary.svelte';
	import Page from '$lib/ui/Page.svelte';
	import DeviceSummary from './DeviceSummary.svelte';
	import Editor from './Editor.svelte';
	import EntryRow from './EntryRow.svelte';
	import {
		entryScores,
		entryTitle,
		journalGroups,
		kinds,
		localTime,
		propose,
		type Consent,
		type Entry
	} from './journal';
	import MovieTotals from './MovieTotals.svelte';
	import MusicPanel from './MusicPanel.svelte';
	import Nutrition from './Nutrition.svelte';
	import OutdoorContext from './OutdoorContext.svelte';
	import Reading from './Reading.svelte';
	import { shiftDay } from './timeline/timeline';
	import WorkTotals from './WorkTotals.svelte';

	let { account }: { account: number } = $props();
	let consents = $state<Consent[]>([]);
	let loaded = $state(false);
	let events = $state<Entry[]>([]);
	let day = $state('');
	let today = $state('');
	let history = $state(false);
	let busy = $state(true);
	let failed = $state(false);
	let error = $state('');
	let text = $state('');
	let phraseError = $state('');
	let draft = $state<Entry>();
	let removing = $state<Entry>();
	let asking = $state(false);
	let offered = false;
	let latest = 0;
	const compact = $derived(draft?.revision === 0 && draft.provenance === 'routine');
	const journal = $derived(
		consents.find((c) => c.source === 'doctorine' && c.purpose === 'journal')
	);
	const active = $derived(!!journal?.granted);
	const sensitive = $derived(
		consents.some((c) => c.source === 'doctorine' && c.purpose === 'sensitive' && c.granted)
	);
	const everOn = (source: string, purpose?: string) =>
		consents.find(
			(c) => c.source === source && (!purpose || c.purpose === purpose) && c.revision > 0
		);
	const outdoors = $derived(everOn('open_meteo'));
	const work = $derived(everOn('device', 'work'));
	const photography = $derived(everOn('device', 'photography'));
	const music = $derived(everOn('device', 'music'));
	const movies = $derived(everOn('device', 'movies'));
	const reading = $derived(everOn('device', 'reading'));
	const nutrition = $derived(everOn('device', 'nutrition'));
	/** A journal that never recorded anything has no days to browse, only the invitation. */
	const browsing = $derived(
		!!journal?.revision ||
			!!everOn('telegram') ||
			!!(outdoors || work || photography || music || movies || reading || nutrition) ||
			events.length > 0
	);
	const rested = $derived(events.some((e) => !e.withdrawn && e.scores?.morning_rest));
	const settled = $derived(!!day && !draft && !busy);
	const heading = $derived.by(() => {
		if (!day) return '';
		const words = new Intl.DateTimeFormat(localeTag(), {
			weekday: 'long',
			day: 'numeric',
			month: 'long',
			year: day.slice(0, 4) === today.slice(0, 4) ? undefined : 'numeric',
			timeZone: 'UTC'
		}).format(new Date(day + 'T00:00:00Z'));
		return words[0].toLocaleUpperCase(localeTag()) + words.slice(1);
	});
	/** The whole life of each entry in order, so versions of one entry stand together. */
	const lives = $derived.by(() => {
		const groups = new Map<string, Entry[]>();
		for (const entry of events) {
			const key = entry.source + '/' + entry.client_id;
			groups.set(key, [...(groups.get(key) ?? []), entry]);
		}
		return [...groups].toReversed().map(([key, versions]) => ({
			key,
			versions: versions.toSorted((a, b) => a.revision - b.revision)
		}));
	});

	onMount(() => {
		today = day = localTime(new Date()).slice(0, 10);
		void refresh();
	});
	/** Reads the day again. Only the newest request may change the page, so quick steps never mix days. */
	async function refresh(loadConsents = true) {
		const request = ++latest;
		busy = true;
		failed = false;
		error = '';
		events = [];
		try {
			if (loadConsents) {
				const current = await api.get<Consent[]>('/api/consents');
				if (request !== latest) return;
				consents = current;
				loaded = true;
			}
			if (active && !offered) {
				offered = true;
				start({ provenance: 'routine' });
				return;
			}
			const entries = await api.get<Entry[]>('/api/journal', {
				query: { from: day, to: day, history: String(history) }
			});
			if (request === latest) events = entries;
		} catch {
			if (request === latest) failed = true;
		} finally {
			if (request === latest) busy = false;
		}
	}

	async function enable() {
		if (!journal || busy) return;
		busy = true;
		try {
			await api.post('/api/consents', {
				...journal,
				account_id: account,
				granted: true,
				revision: journal.revision + 1
			});
			text = '';
			await refresh();
		} catch {
			await refresh();
			error = tr(
				'Nie wiadomo, czy dziennik się włączył. Sprawdź jego stan, zanim spróbujesz ponownie',
				'The change is not confirmed. Check the current state before you try again'
			);
		}
	}
	function startOnSelectedDay(kind = 'check_in', morning = false) {
		const current = localTime(new Date());
		const observed_at =
			day === current.slice(0, 10)
				? current
				: localTime(new Date(day + 'T' + current.slice(11, 19)));
		start({ observed_at, kind, ...(morning ? { morning: {} } : {}) });
	}
	function start(proposal: Partial<Entry>) {
		draft = {
			source: 'doctorine',
			client_id: crypto.randomUUID(),
			revision: 0,
			kind: 'check_in',
			provenance: 'spontaneous',
			...proposal,
			observed_at: proposal.observed_at ?? localTime(new Date())
		};
		error = '';
		text = '';
		phraseError = '';
	}
	function preview(event: SubmitEvent) {
		event.preventDefault();
		if (busy || !text.trim()) return;
		const proposal = propose(text, day);
		if (!proposal) {
			phraseError = tr(
				'Wpisz jedno zdarzenie z dokładną godziną, na przykład „Drzemka o 14:30 przez 20 minut”',
				'Write one event with its exact time in Polish, such as “Drzemka o 14:30 przez 20 minut”'
			);
			return;
		}
		start(proposal);
	}
	async function close(saved?: Entry) {
		const showResults = compact;
		draft = undefined;
		if (!saved) {
			if (showResults) await refresh(false);
			return;
		}
		day = saved.day ?? day;
		history = false;
		toast({ title: tr('Wpis zapisany', 'Entry saved') });
		await refresh();
	}
	async function withdraw() {
		const e = removing;
		if (!e) return;
		await api.post('/api/journal', {
			account_id: account,
			entry: {
				source: e.source,
				client_id: e.client_id,
				revision: e.revision + 1,
				withdrawn: true
			}
		});
		toast({ title: tr('Wpis wycofany', 'Entry withdrawn') });
		void refresh();
	}
	function visit(next: string) {
		if (!next || next === day) return;
		day = next;
		void refresh();
	}
	function blocked(entry: Entry) {
		if (!active) return tr('Najpierw włącz dziennik', 'Turn the journal on first');
		if (!sensitive && entry.scores?.libido)
			return tr('Wymaga zgody na oceny wrażliwe', 'Needs the sensitive ratings consent');
		return undefined;
	}
	const quick = ['nap', 'caffeine', 'meal', 'symptom', 'hobby'];
</script>

{#snippet add()}
	<ActionMenu
		tone="signal"
		align="end"
		items={[
			{
				label: tr('Podsumuj dzień', 'Review the day'),
				icon: 'moon',
				onselect: () => void goto('/journal/evening/' + day)
			},
			{
				label: tr('Poranek', 'Morning'),
				icon: 'sun',
				onselect: () => startOnSelectedDay('check_in', true)
			},
			{
				label: kinds().check_in,
				icon: 'sun',
				onselect: () => startOnSelectedDay()
			},
			{
				label: kinds().sleepiness,
				icon: 'moon',
				onselect: () => start({ kind: 'sleepiness' })
			},
			{
				label: tr('Sygnały z ciała', 'Body signals'),
				description: kinds().yawning,
				onselect: () => startOnSelectedDay('yawning')
			},
			{ separator: true },
			...quick.map((kind) => ({
				label: kinds()[kind],
				onselect: () => startOnSelectedDay(kind)
			})),
			{
				label: tr('Coś innego…', 'Something else…'),
				onselect: () => startOnSelectedDay('focus')
			}
		]}>{tr('Dodaj wpis', 'Add entry')}</ActionMenu
	>
{/snippet}

{#snippet enableButton()}
	<div class="flex flex-wrap items-center gap-x-5 gap-y-3">
		<Button tone="signal" loading={busy} onclick={enable}
			>{tr('Włącz dziennik', 'Turn on the journal')}</Button
		>
		<Link href="/settings/privacy" standalone
			>{tr('Inne źródła i zgody', 'Other sources and consents')}</Link
		>
	</div>
{/snippet}

{#snippet days()}
	<div class="days">
		<IconButton
			toolbar
			icon="chevron-left"
			label={tr('Poprzedni dzień', 'Previous day')}
			disabled={!shiftDay(day, -1)}
			onclick={() => visit(shiftDay(day, -1))}
		/>
		<input
			class="native-field"
			type="date"
			aria-label={tr('Dzień dziennika', 'Journal day')}
			min="0001-01-01"
			max="9999-12-31"
			required
			value={day}
			disabled={busy || !!draft}
			onkeydown={(e) => {
				if (e.key === 'Enter') e.currentTarget.blur();
			}}
			onblur={(e) => {
				if (e.currentTarget.validity.valid) visit(e.currentTarget.value);
				else e.currentTarget.value = day;
			}}
		/>
		<IconButton
			toolbar
			icon="chevron-right"
			label={tr('Następny dzień', 'Next day')}
			disabled={!shiftDay(day, 1)}
			onclick={() => visit(shiftDay(day, 1))}
		/>
		{#if day !== today}
			<Button onclick={() => visit(today)}>{tr('Dziś', 'Today')}</Button>
		{/if}
	</div>
{/snippet}

<Page title={tr('Dziennik', 'Journal')} actions={loaded && active && !compact ? add : undefined}>
	{#if !loaded}
		{#if failed}
			<ErrorState
				title={tr('Nie udało się wczytać dziennika', 'The journal could not load')}
				description={tr(
					'Sprawdź połączenie i spróbuj ponownie',
					'Check your connection and try again'
				)}
				onretry={() => refresh()}
			/>
		{:else}
			<Skeleton rows={3} label={tr('Wczytuję dziennik…', 'Loading the journal…')} />
		{/if}
	{:else if compact && draft}
		<Editor {account} {sensitive} initial={draft} {close} compact />
	{:else}
		{#if !active && (!busy || browsing)}
			<EmptyState
				title={tr('Dziennik jest wyłączony', 'The journal is off')}
				description={tr(
					'Włącz go, aby w kilka sekund zapisywać energię, senność i nastrój. Zgodę wycofasz w każdej chwili, a wpisy zostaną do wglądu.',
					'Turn it on to record energy, sleepiness and mood in a few seconds. You can take the consent back at any time and keep your entries.'
				)}
				action={enableButton}
			/>
			{#if error}<div class="mt-3"><FormError message={error} /></div>{/if}
		{/if}
		{#if browsing}
			<Section
				title={history ? tr('Historia zmian', 'Change history') : heading}
				description={history ? heading : relativeDay(day, today)}
			>
				{@render days()}
				{#if busy}
					<Skeleton rows={3} label={tr('Wczytuję dziennik…', 'Loading the journal…')} />
				{:else if failed}
					<ErrorState
						title={tr('Nie udało się wczytać wpisów', 'Entries could not load')}
						description={tr(
							'Sprawdź połączenie i spróbuj ponownie',
							'Check your connection and try again'
						)}
						onretry={() => refresh()}
					/>
				{:else}
					{#if !events.length}
						<p class="text-secondary">{tr('Brak wpisów z tego dnia', 'No entries for this day')}</p>
					{:else if history}
						{#each lives as life (life.key)}
							<ol role="list" class="life">
								{#each life.versions as entry (entry.revision)}<li>
										<EntryRow {entry} version />
									</li>{/each}
							</ol>
						{/each}
					{:else}
						<ol class="moments" role="list">
							{#each journalGroups(events) as [key, entries] (key)}
								<li>
									{#each entries as entry, index (`${entry.source}/${entry.client_id}/${entry.revision}`)}
										<EntryRow
											{entry}
											groupIndex={entries.length > 1 ? index : undefined}
											previous={entries[index - 1]}
											blocked={blocked(entry)}
											correct={(e) => {
												if (e.evening) {
													void goto('/journal/evening/' + day);
													return;
												}
												error = '';
												draft = e;
											}}
											withdraw={(e) => {
												removing = e;
												asking = true;
											}}
										/>
									{/each}
								</li>
							{/each}
						</ol>
						{#if rested}{#key day}<DeviceSummary {day} />{/key}{/if}
					{/if}
				{/if}
				{#if active && !history}
					<div class="mt-4">
						<Disclosure summary={tr('Zapisz jednym zdaniem', 'Write it as a sentence')}>
							<form class="phrase" onsubmit={preview}>
								<label class="field-label"
									><span>{tr('Jedno zdarzenie', 'One event, in Polish')}</span>
									<TextInput
										bind:value={text}
										maxlength={240}
										autocomplete="off"
										spellcheck={false}
										placeholder="Drzemka o 14:30 przez 20 minut"
										oninput={() => (phraseError = '')}
									/>
								</label>
								<Button type="submit" disabled={busy || !text.trim()}>{tr('Dalej', 'Next')}</Button>
							</form>
							{#if phraseError}<div class="mt-2"><FormError message={phraseError} /></div>{/if}
							<p class="mt-2 text-sm text-secondary">
								{tr(
									'Na przykład „Energia 4 o 08:15” albo „Kawa o 10:00 80 mg”. Tekst zostaje na tym urządzeniu, a przed zapisem zobaczysz gotowy wpis.',
									'This box reads Polish only, such as “Energia 4 o 08:15” or “Kawa o 10:00 80 mg”. The text stays on this device and you review the entry before saving.'
								)}
							</p>
						</Disclosure>
					</div>
				{/if}
				<div class="mt-2 -ms-3">
					<Button
						tone="ghost"
						disabled={busy || !!draft}
						onclick={() => {
							history = !history;
							void refresh();
						}}
						>{history
							? tr('Wróć do wpisów', 'Back to entries')
							: tr('Historia zmian', 'Change history')}</Button
					>
				</div>
			</Section>
		{/if}

		{#if settled && work}{#key day}<WorkTotals {day} />{/key}{/if}
		{#if settled && music}
			{#key `${account}:${day}:${music.revision}`}<MusicPanel {day} {account} {consents} />{/key}
		{/if}
		{#if settled && movies}
			{#key `${account}:${day}:${movies.revision}`}<MovieTotals {day} {account} />{/key}
		{/if}
		{#if settled && reading}
			{#key `${account}:${day}:${reading.revision}`}<Reading {day} {account} {consents} />{/key}
		{/if}
		{#if settled && nutrition}
			{#key `${account}:${day}:${nutrition.revision}`}<Nutrition {day} {account} {consents} />{/key}
		{/if}
		{#if settled && photography}
			{#key `${account}:${day}:${photography.revision}`}
				<PhotographySummary {day} {account} granted={photography.granted} />
			{/key}
		{/if}
		{#if settled && outdoors}
			{#key JSON.stringify( [account, day, consents.filter((c) => c.source === 'open_meteo')] )}<OutdoorContext
					{day}
					{account}
					{consents}
				/>{/key}
		{/if}
	{/if}
</Page>

{#if draft && !compact}
	<Editor {account} {sensitive} initial={draft} {close} />
{/if}

<ConfirmDialog
	bind:open={asking}
	title={tr('Wycofać ten wpis?', 'Withdraw this entry?')}
	consequence={removing
		? `${[entryTitle(removing), ...entryScores(removing).map(([name, value]) => `${name} ${value}/5`), formatDate(removing.observed_at)].join(', ')}. ${tr('Zniknie z dziennika, a wcześniejsze wersje zostaną w historii i eksporcie', 'It leaves the journal. Earlier versions stay in history and export')}`
		: ''}
	confirmLabel={tr('Wycofaj wpis', 'Withdraw entry')}
	failedLabel={() =>
		tr(
			'Nie wiadomo, czy wpis został wycofany. Odśwież stronę i sprawdź',
			'The withdrawal is not confirmed. Reload the page and check'
		)}
	tone="stop"
	onconfirm={withdraw}
/>

<style>
	.days {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-2);
		margin-block-end: var(--sui-space-3);
	}
	.days > :global(:first-child) {
		margin-inline-start: calc(-1 * var(--sui-space-2));
	}
	.days input {
		inline-size: 9.5rem;
	}
	.life + :global(.life) {
		margin-block-start: var(--sui-space-3);
		border-block-start: var(--sui-stroke) solid var(--sui-border-strong);
	}
	.moments > li,
	.life > li {
		padding-block: var(--sui-space-4);
	}
	.moments > li + li,
	.life > li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.phrase {
		display: grid;
		grid-template-columns: minmax(0, 26rem) auto;
		align-items: end;
		gap: var(--sui-space-2);
	}
</style>

<script lang="ts">
	import {
		Button,
		Callout,
		Checkbox,
		ConfirmDialog,
		FormError,
		Link,
		Pill,
		Section,
		TextInput,
		toast
	} from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import { formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import {
		emptyCandidate,
		parsePage,
		confirmedResults,
		doubtText,
		type Candidate
	} from '$lib/report';
	import { markerKey } from '$lib/markers';
	import { serverText } from '$lib/serverText';
	import type { DocumentRecord, Examination } from '$lib/types';
	import Page from '$lib/ui/Page.svelte';

	let {
		report,
		examinations,
		documents,
		close
	}: {
		report: DocumentRecord;
		examinations: Examination[];
		documents: DocumentRecord[];
		close: () => void;
	} = $props();

	let page = $state(1);
	let pages = $state<number | null>(null);
	let image = $state('');
	let examDate = $state('');
	let busy = $state(false);
	let saving = $state(false);
	let note = $state('');
	let pageDate = $state('');
	let error = $state('');
	let leaving = $state(false);
	let rows = $state<Candidate[]>([]);
	let editing = $state.raw<Candidate[]>([]);
	let sheet = $state<HTMLElement>();
	const loaded = new Set<number>();
	let selected = $derived(rows.filter((r) => r.confirmed));
	let listed = $derived(rows.filter((r) => r.page === page));
	let previous = $derived(
		examinations.filter((e) => e.results.some((r) => r.source_sha256 === report.sha256_hex))
	);
	let repeated = $derived(
		documents.some((d) => d.id !== report.id && d.sha256_hex === report.sha256_hex)
	);
	let tooLarge = $derived(report.size_bytes > 16 * 1024 * 1024);
	let last = $derived(page >= (pages ?? 100));
	let missing = $derived(
		!selected.length
			? tr('Najpierw zaznacz zgodne wyniki', 'Tick the results that match first')
			: !examDate
				? tr('Podaj datę badania', 'Enter the exam date')
				: selected.some(duplicate)
					? tr('Odznacz wyniki, które są już zapisane', 'Untick the results already saved')
					: ''
	);
	const controller = new AbortController();

	onMount(() => {
		if (!tooLarge) void showPage(1);
		return () => controller.abort();
	});

	async function showPage(number: number, ocr = false) {
		if (busy || saving) return;
		busy = true;
		page = number;
		image = '';
		note = '';
		pageDate = '';
		error = '';
		try {
			const preview = await api.get<{
				image: string;
				pages: number;
				text: string;
				warning?: string;
			}>(`/api/documents/${report.id}/preview`, {
				query: { page, ocr: ocr ? 1 : 0 },
				signal: controller.signal
			});
			image = preview.image;
			pages = preview.pages;
			const parsed = parsePage(preview.text, page, ocr);
			if (!examDate && !selected.length) examDate = parsed.date;
			pageDate = parsed.date;
			if (!loaded.has(page) || ocr) {
				const additions = parsed.rows.filter(
					(r) => !rows.some((old) => old.page === page && old.original === r.original)
				);
				rows.push(...additions.slice(0, 300 - rows.length));
				loaded.add(page);
			}
			if (preview.warning) note = serverText(preview.warning);
			else if (!parsed.rows.length)
				note = ocr
					? tr(
							'Na obrazie też nie ma wyników, które umiemy odczytać. Dodaj je ręcznie.',
							'No results could be read from the image either. Add them by hand.'
						)
					: tr(
							'Nie znaleziono wyników na tej stronie. Jeśli to skan, użyj „Odczytaj z obrazu”.',
							'No results found on this page. If it is a scan, use “Read from the image”.'
						);
		} catch (e) {
			note =
				e instanceof Error
					? e.message
					: tr('Nie udało się pokazać strony', 'The page could not be shown');
		} finally {
			busy = false;
		}
	}

	function turn(number: number) {
		sheet?.scrollIntoView?.({ block: 'start' });
		void showPage(number);
	}

	function duplicate(row: Candidate) {
		return previous.some(
			(exam) =>
				exam.exam_date === examDate &&
				exam.results.some(
					(result) =>
						result.source_sha256 === report.sha256_hex &&
						result.source_page === row.page &&
						result.test_key === row.key.trim()
				)
		);
	}

	function sameDay(row: Candidate) {
		return examinations.some(
			(exam) =>
				exam.exam_date === examDate &&
				exam.results.some((result) => result.test_key === row.key.trim())
		);
	}

	function addByHand() {
		rows.push(emptyCandidate(page));
		editing = [...editing, rows[rows.length - 1]];
	}

	function toggleEdit(row: Candidate) {
		editing = editing.includes(row) ? editing.filter((r) => r !== row) : [...editing, row];
	}

	function leave() {
		if (selected.length) leaving = true;
		else close();
	}

	async function save() {
		if (busy || saving || !examDate || !selected.length) return;
		saving = true;
		error = '';
		try {
			const results = confirmedResults(rows);
			const saved = await api.post<Examination>(`/api/documents/${report.id}/confirm`, {
				exam_date: examDate,
				sha256_hex: report.sha256_hex,
				results
			});
			await goto('/examinations/' + saved.id, { invalidateAll: true });
			toast({ title: tr('Wyniki zapisane', 'Results saved') });
		} catch (e) {
			error =
				e instanceof Error
					? e.message
					: tr('Nie udało się zapisać wyników', 'The results could not be saved');
		} finally {
			saving = false;
		}
	}
</script>

<Page
	title={tr('Odczyt wyników', 'Read results')}
	description={tooLarge
		? report.title
		: tr(
				'Porównaj każdą wartość z oryginałem i zaznacz zgodne. Nic nie trafi do historii przed zapisem.',
				'Compare each value with the original and tick those that match. Nothing joins your history until you save.'
			)}
>
	{#snippet actions()}
		<Button type="button" disabled={saving} onclick={leave}
			>{tr('Zamknij bez zapisu', 'Close without saving')}</Button
		>
	{/snippet}

	{#if tooLarge}
		<Callout title={tr('Ten plik jest za duży', 'This file is too large')}>
			{tr(
				'Odczyt działa dla plików PDF do 16 MB. Wyniki można',
				'Reading works for PDFs up to 16 MB. You can'
			)}
			<Link href="/examinations?add">{tr('wpisać ręcznie', 'type the results in')}</Link>
		</Callout>
	{:else}
		{#if repeated || previous.length}
			<div class="pb-4">
				<Callout
					tone="warning"
					title={previous.length
						? tr('Z tego PDF-u są już zapisane wyniki', 'This PDF already has saved results')
						: tr('Ten PDF dodano więcej niż raz', 'This PDF was added more than once')}
				>
					{tr('Sprawdź, czy nic się nie powtarza', 'Check for duplicates')}
				</Callout>
			</div>
		{/if}
		<div class="review">
			<div class="original" bind:this={sheet}>
				<div class="head">
					<h2>
						{tr('Oryginał', 'Original')}
						<span
							>{report.title}, {pages
								? tr(`strona ${page} z ${pages}`, `page ${page} of ${pages}`)
								: tr(`strona ${page}`, `page ${page}`)}</span
						>
					</h2>
					<div class="flex gap-2">
						<Button disabled={busy || saving || page === 1} onclick={() => showPage(page - 1)}
							>{tr('Poprzednia', 'Previous')}</Button
						>
						<Button disabled={busy || saving || last} onclick={() => showPage(page + 1)}
							>{tr('Następna', 'Next')}</Button
						>
					</div>
				</div>
				{#if busy}
					<p role="status" class="sheet waiting">
						{tr('Czytam stronę na tym serwerze…', 'Reading the page on this server…')}
					</p>
				{:else if image}
					<div class="sheet">
						<img
							alt={tr(`Strona ${page} oryginalnego PDF-u`, `Page ${page} of the original PDF`)}
							src={'data:image/png;base64,' + image}
						/>
					</div>
				{:else}
					<p class="sheet waiting">
						{tr(
							'Nie ma podglądu. Pobierz PDF i sprawdź w nim numer strony, zanim wpiszesz wyniki.',
							'There is no preview. Download the PDF and check the page number there before you type results.'
						)}
					</p>
				{/if}
				<div class="flex flex-wrap items-center gap-2">
					<Button disabled={busy || saving} onclick={() => showPage(page, true)}
						>{tr('Odczytaj z obrazu', 'Read from the image')}</Button
					>
					<Button tone="ghost" href={`/api/documents/${report.id}/download`}
						>{tr('Pobierz PDF', 'Download the PDF')}</Button
					>
				</div>
				{#if note}<p role="status" class="text-sm">{note}</p>{/if}
			</div>

			<fieldset disabled={busy || saving}>
				<legend class="sr-only">{tr('Wyniki do sprawdzenia', 'Results to check')}</legend>
				<Section title={tr('1. Sprawdź datę badania', '1. Check the exam date')}>
					<label class="field-label date">
						<span>{tr('Data badania', 'Exam date')}</span>
						<input
							class="native-field"
							type="date"
							bind:value={examDate}
							oninput={() => {
								for (const r of rows) r.confirmed = false;
							}}
						/>
					</label>
					{#if pageDate && pageDate !== examDate}
						<p role="status" class="mt-2 text-sm font-semibold">
							{tr(
								`Na tej stronie jest data ${formatDate(pageDate)}. Wyniki z różnych dni zapisz osobno.`,
								`This page shows ${formatDate(pageDate)}. Save results from different days separately.`
							)}
						</p>
					{/if}
				</Section>

				<Section
					title={tr('2. Zaznacz zgodne wyniki', '2. Tick the results that match')}
					count={listed.length || undefined}
				>
					<ul role="list" class="candidates">
						{#each listed as row (row)}
							{const known = $derived(duplicate(row))}
							{const edited = $derived(editing.includes(row))}
							<li>
								<div class="candidate">
									<Checkbox class="w-full" disabled={known} bind:checked={row.confirmed}>
										<span class="reading">
											<strong>{row.name || tr('Nowy wynik', 'New result')}</strong>
											<span class="figure">{row.value} <span>{row.unit}</span></span>
											<span class="range"
												>{row.reference
													? `${tr('norma', 'range')} ${row.reference}`
													: tr('bez normy', 'no range')}</span
											>
										</span>
									</Checkbox>
									<Button
										type="button"
										tone="ghost"
										aria-expanded={edited}
										aria-label={edited
											? tr(`Zwiń ${row.name}`, `Close ${row.name}`)
											: tr(`Popraw ${row.name}`, `Edit ${row.name}`)}
										onclick={() => toggleEdit(row)}
										>{edited ? tr('Zwiń', 'Close') : tr('Popraw', 'Edit')}</Button
									>
								</div>
								{#if known}
									<p class="notice">
										<Pill tone="warning">{tr('Już zapisany', 'Already saved')}</Pill>
										{tr(
											`Ten wynik ze strony ${page} jest już w historii`,
											`This result from page ${page} is already in your history`
										)}
									</p>
								{:else if sameDay(row)}
									<p class="notice">
										<Pill tone="warning">{tr('Sprawdź', 'Check')}</Pill>
										{tr(
											'Ten wskaźnik ma już wynik z tego dnia',
											'This marker already has a result on this day'
										)}
									</p>
								{/if}
								{#if row.doubt}
									<p class="notice">
										<Pill tone="warning">{tr('Sprawdź', 'Check')}</Pill>
										{doubtText(row.doubt)}
									</p>
								{/if}
								<div class="edit" hidden={!edited}>
									<div class="grid grid-cols-2 gap-3" oninput={() => (row.confirmed = false)}>
										<label class="field-label col-span-2">
											<span>{tr('Nazwa', 'Name')}</span>
											<TextInput
												maxlength={200}
												value={row.name}
												oninput={(event) => {
													if (row.key === markerKey(row.name))
														row.key = markerKey(event.currentTarget.value);
													row.name = event.currentTarget.value;
												}}
											/>
										</label>
										<label class="field-label">
											<span>{tr('Wartość, np. <0,2', 'Value, such as <0.2')}</span>
											<TextInput maxlength={120} bind:value={row.value} />
										</label>
										<label class="field-label">
											<span>{tr('Jednostka', 'Unit')}</span>
											<TextInput maxlength={80} bind:value={row.unit} />
										</label>
										<label class="field-label">
											<span>{tr('Norma, np. 0–5 lub <5', 'Range, such as 0–5 or <5')}</span>
											<TextInput maxlength={120} bind:value={row.reference} />
										</label>
										<label class="field-label">
											<span>{tr('Klucz w historii', 'History key')}</span>
											<TextInput maxlength={120} bind:value={row.key} />
										</label>
									</div>
									<p class="text-secondary">
										{tr(
											'Ten sam klucz łączy wynik z wcześniejszymi wartościami',
											'The same key joins this result with earlier values'
										)}
									</p>
									{#if row.original}
										<p class="text-secondary">
											{tr('W pliku:', 'In the file:')} <bdi>{row.original}</bdi>
										</p>
									{/if}
									<div>
										<Button
											type="button"
											onclick={() => (rows = rows.filter((r) => r !== row))}
											tone="stop-quiet">{tr('Usuń z listy', 'Remove from the list')}</Button
										>
									</div>
								</div>
							</li>
						{/each}
					</ul>
					<div class="mt-3">
						<Button type="button" tone="add" disabled={rows.length >= 300} onclick={addByHand}
							>{tr('Dodaj brakujący wynik', 'Add a missing result')}</Button
						>
					</div>
				</Section>

				<Section
					title={tr('3. Zapisz', '3. Save')}
					description={pages && pages > 1
						? tr(
								'Zapiszą się razem wyniki zaznaczone na wszystkich stronach',
								'Results ticked on every page are saved together'
							)
						: undefined}
				>
					{#if selected.length}
						<p class="mb-3 text-sm text-secondary">
							{tr('Zaznaczone:', 'Ticked:')}
							{selected
								.map((row) => `${row.name || row.key} (${tr('s.', 'p.')} ${row.page})`)
								.join(', ')}
						</p>
					{/if}
					{#if error}<div class="mb-3"><FormError message={error} /></div>{/if}
					<div class="flex flex-wrap items-center gap-3">
						{#if pages && !last}
							<Button type="button" onclick={() => turn(page + 1)}
								>{tr('Sprawdź następną stronę', 'Check the next page')}</Button
							>
						{/if}
						<Button type="button" disabled={!!missing} loading={saving} onclick={save} tone="signal"
							>{selected.length
								? `${tr('Zapisz', 'Save')} ${count(selected.length, ['wynik', 'wyniki', 'wyników'], ['result', 'results'])}`
								: tr('Zapisz wyniki', 'Save results')}</Button
						>
						{#if missing}<span class="text-sm text-secondary">{missing}</span>{/if}
					</div>
				</Section>
			</fieldset>
		</div>
	{/if}
</Page>

<ConfirmDialog
	bind:open={leaving}
	title={tr('Zamknąć bez zapisu?', 'Close without saving?')}
	consequence={tr(
		'Zaznaczenia i poprawki przepadną. Sam PDF zostanie w dokumentach.',
		'Your ticks and edits are lost. The PDF itself stays in Documents.'
	)}
	confirmLabel={tr('Zamknij bez zapisu', 'Close without saving')}
	cancelLabel={tr('Wróć do sprawdzania', 'Keep checking')}
	tone="stop"
	onconfirm={close}
/>

<style>
	.review {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: var(--sui-rhythm-section-gap) var(--sui-space-8);
	}
	fieldset,
	.original {
		min-inline-size: 0;
	}
	.original {
		display: grid;
		gap: var(--sui-space-3);
		scroll-margin-block-start: var(--sui-space-4);
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-2);
	}
	.head h2 {
		font-size: 1.0625rem;
		font-weight: 600;
	}
	.head h2 span {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		font-weight: 400;
	}
	.sheet {
		max-block-size: 75vh;
		overflow: auto;
		border: var(--sui-stroke) solid var(--sui-border-subtle);
		border-radius: var(--sui-radius-surface);
		background: var(--sui-surface-base);
	}
	.sheet img {
		inline-size: 100%;
		min-inline-size: 48rem;
	}
	.waiting {
		display: grid;
		place-items: center;
		min-block-size: 16rem;
		padding: var(--sui-space-5);
		color: var(--sui-text-secondary);
		text-align: center;
	}
	.date {
		max-inline-size: 14rem;
	}
	.candidates li {
		padding-block: var(--sui-space-2);
	}
	.candidates li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.reading {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: var(--sui-row-copy-gap) var(--sui-space-3);
	}
	.reading > * {
		display: block;
		text-box: trim-both cap alphabetic;
	}
	.reading strong {
		font-weight: 600;
	}
	.figure {
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.figure span,
	.range {
		color: var(--sui-text-secondary);
		font-weight: 400;
	}
	.candidate {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: center;
		gap: var(--sui-space-2);
		margin-inline-start: calc(-1 * var(--sui-space-2));
	}
	.notice,
	.edit {
		padding-inline-start: calc(var(--sui-space-2) + 1.125rem);
		font-size: var(--sui-font-size-control);
	}
	.notice {
		padding-block-end: var(--sui-space-1);
	}
	.edit:not([hidden]) {
		display: grid;
		gap: var(--sui-space-3);
		padding-block: var(--sui-space-2) var(--sui-space-3);
	}
	@media (min-width: 64rem) {
		.review {
			grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		}
		.original {
			position: sticky;
			inset-block-start: var(--sui-space-4);
		}
	}
</style>

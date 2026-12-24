<script lang="ts">
	import {
		Button,
		Checkbox,
		Disclosure,
		FormError,
		Link,
		Section,
		SegmentedControl,
		TextInput
	} from '@smykla-skalski/sui';
	import { onMount, onDestroy } from 'svelte';
	import { getLocalTimeZone, today } from '@internationalized/date';
	import { api, ApiError } from '$lib/apiClient';
	import { formatRange } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import {
		sectionName,
		selectedSections,
		visitSections,
		type Section as Part,
		type VisitData
	} from '$lib/visit';
	import license from 'dejavu-fonts-ttf/LICENSE?url';

	const fewRows = 6;
	const spans: Record<string, { days?: number; months?: number; years?: number }> = {
		month: { days: 30 },
		quarter: { months: 3 },
		year: { years: 1 }
	};

	let from = $state(''),
		to = $state(''),
		pressure = $state(false);
	let span = $state<string | null>('month');
	let records = $state.raw<VisitData | null>(null);
	let questions = $state(['', '', '']);
	let excluded = $state.raw(new Set<string>());
	let busy = $state(false),
		error = $state(''),
		preview = $state('');
	let disposed = false;
	const sections = $derived(records ? visitSections(records, excluded) : []);
	const filled = $derived(sections.filter((s) => s.rows.length));
	const selected = $derived(selectedSections(sections, excluded, questions));
	const total = $derived(selected.reduce((sum, section) => sum + section.rows.length, 0));
	onMount(() => choose('month'));
	onDestroy(() => {
		disposed = true;
		clearPreview();
	});

	/** Sets the dates of a ready-made period. An own period keeps the dates it opens with. */
	function choose(next: string | null) {
		reset();
		span = next;
		const length = next && spans[next];
		if (!length) return;
		const end = today(getLocalTimeZone());
		from = end.subtract(length).toString();
		to = end.toString();
	}

	function clearPreview() {
		if (preview) URL.revokeObjectURL(preview);
		preview = '';
		error = '';
	}
	function reset() {
		clearPreview();
		records = null;
	}
	function toggle(id: string) {
		clearPreview();
		const next = new Set(excluded);
		if (next.has(id)) next.delete(id);
		else next.add(id);
		excluded = next;
	}
	function chosen({ id }: Part): number {
		return selected.find((s) => s.id === id)?.rows.length ?? 0;
	}
	function readRecords() {
		return api.get<VisitData>('/api/visit-summary', {
			query: { from, to, pressure: String(pressure) }
		});
	}
	async function loadRecords() {
		reset();
		busy = true;
		try {
			records = await readRecords();
		} catch (e) {
			error =
				e instanceof ApiError
					? e.message
					: tr('Nie udało się wczytać danych', 'Could not load visit records');
		} finally {
			busy = false;
		}
	}

	async function generate() {
		clearPreview();
		busy = true;
		try {
			const fresh = await readRecords();
			if (JSON.stringify(fresh) !== JSON.stringify(records)) {
				records = fresh;
				error = tr(
					'Dane się zmieniły. Sprawdź wybór i przygotuj PDF jeszcze raz.',
					'Records changed. Review your selection before generating a new PDF.'
				);
				return;
			}
			const { visitPdf, LayoutError } = await import('$lib/visitPdf');
			try {
				const bytes = await visitPdf(from, to, selected);
				if (!disposed)
					preview = URL.createObjectURL(
						new Blob([new Uint8Array(bytes)], { type: 'application/pdf' })
					);
			} catch (e) {
				error =
					e instanceof LayoutError
						? e.message
						: tr('Nie udało się utworzyć pliku PDF', 'Could not create the local PDF');
			}
		} catch (e) {
			records = null;
			error =
				e instanceof ApiError
					? e.message
					: tr(
							'Nie udało się przygotować podglądu. Wczytaj dane ponownie.',
							'Could not prepare the preview. Reload the records.'
						);
		} finally {
			busy = false;
		}
	}
</script>

<Page
	title={tr('Wizyta u lekarza', 'Doctor visit')}
	description={tr(
		'Przygotuj jedną stronę A4 z danymi i pytaniami na wizytę',
		'Prepare one A4 page with your records and questions'
	)}
>
	<form
		class="visit"
		onsubmit={(e) => {
			e.preventDefault();
			void loadRecords();
		}}
	>
		<fieldset disabled={busy}>
			<Section title={tr('1. Wybierz okres', '1. Choose a period')}>
				<div class="grid justify-items-start gap-4">
					<div class="w-full">
						<SegmentedControl
							label={tr('Okres', 'Period')}
							hideLabel
							bind:value={() => span, choose}
							options={[
								{ value: 'month', label: tr('30 dni', '30 days') },
								{ value: 'quarter', label: tr('3 miesiące', '3 months') },
								{ value: 'year', label: tr('Rok', 'Year') },
								{ value: 'own', label: tr('Inny', 'Custom') }
							]}
						/>
					</div>
					{#if span === 'own'}
						<div class="grid w-full max-w-md grid-cols-2 gap-3" oninput={reset}>
							<label class="field-label"
								><span>{tr('Od', 'From')}</span><input
									class="native-field"
									type="date"
									required
									bind:value={from}
									max={to}
								/></label
							>
							<label class="field-label"
								><span>{tr('Do', 'To')}</span><input
									class="native-field"
									type="date"
									required
									bind:value={to}
									min={from}
								/></label
							>
						</div>
					{:else if from}
						<p class="text-secondary">{formatRange(from, to)}</p>
					{/if}
					<div class="bleed" oninput={reset}>
						<Checkbox
							bind:checked={pressure}
							label={tr('Dołącz średnie ciśnienie', 'Include blood pressure')}
							description={tr('Dla okresu do 31 dni', 'For periods up to 31 days')}
						/>
					</div>
					<Button type="submit" tone={records ? 'default' : 'signal'} loading={busy && !records}
						>{tr('Wczytaj dane', 'Load records')}</Button
					>
				</div>
			</Section>
		</fieldset>
	</form>

	{#if records}
		<fieldset disabled={busy} class="choices">
			<Section
				title={tr('2. Wybierz, co zabrać', '2. Choose what to take')}
				description={filled.length
					? tr('Odznacz to, czego lekarz nie potrzebuje', 'Untick what the doctor does not need')
					: undefined}
			>
				{#if filled.length}
					<ul role="list" class="groups">
						{#each filled as section (section.id)}
							{const included = $derived(!excluded.has(section.id))}
							<li>
								<div class="bleed">
									<Checkbox checked={included} onchange={() => toggle(section.id)}>
										<strong>{sectionName(section.id)}</strong>
										{#if section.id !== 'pressure'}
											<span class="text-secondary"
												>{chosen(section)} {tr('z', 'of')} {section.rows.length}</span
											>
										{/if}
									</Checkbox>
								</div>
								{#if included}
									<div class="entries">
										{#if section.rows.length > fewRows}
											<Disclosure summary={tr('Wybierz pojedyncze', 'Choose one by one')}>
												{@render entries(section)}
											</Disclosure>
										{:else}
											{@render entries(section)}
										{/if}
									</div>
								{/if}
							</li>
						{/each}
					</ul>
				{:else}
					<p class="text-secondary">
						{tr(
							'Nie ma zapisów z tego okresu. Wybierz dłuższy.',
							'No records for this period. Choose a longer one.'
						)}
					</p>
				{/if}
			</Section>

			<Section
				title={tr('3. Wpisz pytania do lekarza', '3. Write your questions')}
				description={tr(
					'Do trzech. Trafią tylko do PDF-u i nie zapiszą się w Doctorine.',
					'Up to three. They go only into the PDF and are not saved in Doctorine.'
				)}
			>
				<div class="grid max-w-2xl gap-2">
					{#each questions as _, i}
						<TextInput
							aria-label={tr(`Pytanie ${i + 1}`, `Question ${i + 1}`)}
							placeholder={tr(`Pytanie ${i + 1} (opcjonalnie)`, `Question ${i + 1} (optional)`)}
							bind:value={questions[i]}
							oninput={clearPreview}
							autocomplete="off"
							spellcheck="false"
						/>
					{/each}
				</div>
			</Section>
		</fieldset>

		<Section
			title={tr('Podgląd i wydruk', 'Preview and print')}
			description={total
				? `${count(total, ['pozycja', 'pozycje', 'pozycji'], ['entry', 'entries'])}, ${tr('a na stronie A4 mieści się około 30', 'and one A4 page holds about 30')}`
				: undefined}
		>
			<div class="grid gap-4">
				<div class="flex flex-wrap items-center gap-3">
					{#if preview}
						<Button href={preview} download="doctorine-wizyta.pdf" tone="signal"
							>{tr('Pobierz PDF', 'Download PDF')}</Button
						>
						<Button onclick={clearPreview}>{tr('Zamknij podgląd', 'Close preview')}</Button>
					{:else}
						<Button onclick={generate} disabled={busy} tone="signal"
							>{tr('Pokaż PDF', 'Preview PDF')}</Button
						>
					{/if}
				</div>
				{#if error}<FormError message={error} />{/if}
				{#if preview}
					<p class="text-sm text-secondary">
						{tr(
							'Wydrukuj z podglądu albo pobierz plik',
							'Print from the preview or download the file'
						)}
					</p>
					<iframe
						title={tr('Podgląd PDF na wizytę', 'Visit PDF preview')}
						src={preview}
						class="h-[80vh] w-full rounded-md border border-line"
					></iframe>
				{/if}
			</div>
		</Section>
	{:else if error}
		<div class="mt-4"><FormError message={error} /></div>
	{/if}
	{#if busy}<p role="status" class="mt-4 text-secondary">
			{tr('Przygotowuję dane…', 'Preparing summary…')}
		</p>{/if}

	<div class="about">
		<Disclosure summary={tr('Jak powstaje ten PDF', 'How this PDF is made')}>
			<div class="grid max-w-prose gap-3 text-sm">
				<p>
					{tr(
						'Plik powstaje w tej przeglądarce i jest zawsze po polsku. Pytania nie opuszczają tego urządzenia.',
						'The file is made in this browser and is always in Polish. Your questions stay on this device.'
					)}
				</p>
				<p>
					{tr(
						'Historia leczenia obejmuje tylko zdarzenia z datą w wybranym okresie, a zaplanowane badania wszystkie terminy.',
						'Treatment history covers only dated events in the period. Planned tests include all due dates.'
					)}
				</p>
				<p>
					{tr(
						'Zmiany porównują pierwszą i ostatnią zaznaczoną wartość liczbową w tej samej jednostce.',
						'Changes compare the first and last selected numeric values in the same unit.'
					)}
				</p>
				<p>
					<Link href={license} download="DejaVu-LICENSE.txt"
						>{tr('Licencja czcionki DejaVu', 'DejaVu font license')}</Link
					>
				</p>
			</div>
		</Disclosure>
	</div>
</Page>

{#snippet entries(section: Part)}
	<div class={['list', { many: section.rows.length > fewRows }]}>
		{#each section.rows as row (row.id)}
			<Checkbox
				checked={!excluded.has(row.id)}
				onchange={() => toggle(row.id)}
				label={row.label ?? row.text}
				description={row.note}
			/>
		{/each}
	</div>
{/snippet}

<style>
	fieldset {
		min-inline-size: 0;
	}
	.choices,
	.about {
		margin-block-start: var(--sui-rhythm-section-gap);
	}
	.bleed {
		margin-inline-start: calc(-1 * var(--sui-space-2));
	}
	.groups li {
		padding-block: var(--sui-space-2);
	}
	.groups li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.entries {
		padding-inline-start: calc(var(--sui-space-2) + 1.125rem);
	}
	.list {
		display: grid;
		justify-items: start;
		max-inline-size: 42rem;
		margin-inline-start: calc(-1 * var(--sui-space-2));
	}
	.many {
		max-inline-size: none;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
		align-items: start;
	}
	@media print {
		:global(.page):has(> .visit) {
			display: none;
		}
	}
</style>

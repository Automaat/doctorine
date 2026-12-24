<script lang="ts">
	import {
		Button,
		ConfirmDialog,
		Disclosure,
		EmptyState,
		IconButton,
		Pill,
		Section,
		Textarea,
		TextInput,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '$lib/apiClient';
	import { formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import type { Examination } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import { buildResults, definitionOptions, type ResultDraft } from './drafts';
	import { byYear, coverage, examName, flagged, flaggedText, ownTitle, resultCount } from './exam';
	import ResultRows from './ResultRows.svelte';

	let { data }: { data: PageData } = $props();
	let adding = $state(page.url.searchParams.has('add'));
	let drafts = $state<ResultDraft[]>([]);
	let removing = $state<Examination | null>(null);
	let asking = $state(false);

	const years = $derived(byYear(data.examinations));
	const definitions = $derived(definitionOptions(data.examinations));

	function value(form: FormData, key: string): string | null {
		return String(form.get(key) ?? '').trim() || null;
	}

	async function add(form: FormData) {
		const results = buildResults(drafts);
		await api.post('/api/examinations', {
			title: value(form, 'title'),
			exam_date: value(form, 'exam_date'),
			category: value(form, 'category') ?? 'general',
			facility: value(form, 'facility'),
			result_status: value(form, 'result_status'),
			summary: value(form, 'summary'),
			notes: value(form, 'notes'),
			results
		});
		await invalidateAll();
		toast({ title: tr('Badanie zapisane', 'Exam saved') });
	}

	async function remove() {
		if (!removing) return;
		await api.del(`/api/examinations/${removing.id}`);
		await invalidateAll();
		toast({ title: tr('Badanie usunięte', 'Exam deleted') });
	}

	function rowName(exam: Examination, outside: number): string {
		return [
			formatDate(exam.exam_date),
			ownTitle(exam),
			exam.results.length ? resultCount(exam.results.length) : null,
			outside ? flaggedText(outside) : null
		]
			.filter(Boolean)
			.join(', ');
	}
</script>

{#snippet byHand()}
	<Button onclick={() => (adding = true)}>{tr('Wpisz ręcznie', 'Add by hand')}</Button>
{/snippet}
{#snippet fromPdf()}
	<Button href="/documents?add" tone="signal">{tr('Dodaj PDF', 'Add a PDF')}</Button>
{/snippet}

<Page
	title={tr('Badania', 'Exams')}
	description={data.examinations.length
		? `${count(data.examinations.length, ['badanie', 'badania', 'badań'], ['exam', 'exams'])}, ${tr('od najnowszych', 'newest first')}`
		: undefined}
>
	{#snippet actions()}
		{@render byHand()}
		{@render fromPdf()}
	{/snippet}

	{#each years as { year, items } (year)}
		<Section title={year}>
			<ul role="list" class="exams">
				{#each items as exam (exam.id)}
					{const title = $derived(ownTitle(exam))}
					{const outside = $derived(flagged(exam))}
					{const covers = $derived(coverage(exam) || exam.summary || '')}
					<li>
						<a href={`/examinations/${exam.id}`} aria-label={rowName(exam, outside)}></a>
						<span class="date">{formatDate(exam.exam_date, 'day')}</span>
						<span class="name">
							<strong
								>{title ??
									(exam.results.length
										? resultCount(exam.results.length)
										: tr('Bez wartości', 'No values'))}</strong
							>
							{#if title && exam.results.length}
								<span class="quiet">{resultCount(exam.results.length)}</span>
							{/if}
							{#if outside}<Pill tone="danger">{flaggedText(outside)}</Pill>{/if}
						</span>
						<span class="covers quiet" title={covers}>{covers}</span>
						<span class="delete">
							<IconButton
								icon="trash"
								label={`${tr('Usuń badanie z', 'Delete the exam of')} ${formatDate(exam.exam_date)}`}
								onclick={() => {
									removing = exam;
									asking = true;
								}}
							/>
						</span>
					</li>
				{/each}
			</ul>
		</Section>
	{:else}
		<EmptyState
			title={tr('Nie ma jeszcze badań', 'No exams yet')}
			description={tr(
				'Dodaj PDF z laboratorium albo wpisz wyniki ręcznie',
				'Add a lab PDF or type the results yourself'
			)}
			action={fromPdf}
		/>
	{/each}
</Page>

<FormModal
	bind:open={adding}
	size="wide"
	title={tr('Wpisz badanie', 'Add an exam')}
	submitLabel={tr('Zapisz badanie', 'Save exam')}
	save={add}
>
	<div class="grid gap-4 md:grid-cols-[minmax(0,1fr)_12rem]">
		<label class="field-label">
			<span>{tr('Nazwa', 'Title')}</span>
			<TextInput
				name="title"
				maxlength={200}
				placeholder={tr('Np. Morfologia', 'For example Blood count')}
				autocomplete="off"
				required
			/>
		</label>
		<label class="field-label">
			<span>{tr('Data badania', 'Exam date')}</span>
			<input name="exam_date" type="date" class="native-field" required />
		</label>
	</div>
	<ResultRows bind:drafts {definitions} />
	<Disclosure
		summary={tr('Więcej szczegółów', 'More details')}
		hint={tr('placówka, ocena, notatki', 'facility, status, notes')}
	>
		<div class="grid gap-4 md:grid-cols-2">
			<label class="field-label">
				<span>{tr('Placówka', 'Facility')}</span>
				<TextInput name="facility" maxlength={200} />
			</label>
			<label class="field-label">
				<span>{tr('Rodzaj badania', 'Category')}</span>
				<TextInput
					name="category"
					maxlength={80}
					placeholder={tr('Np. USG albo konsultacja', 'For example ultrasound')}
				/>
			</label>
			<label class="field-label md:col-span-2">
				<span>{tr('Ocena całego badania', 'Overall result')}</span>
				<select name="result_status" class="native-field">
					<option value="unknown">{tr('Bez oceny', 'Not rated')}</option>
					<option value="normal">{tr('W normie', 'Normal')}</option>
					<option value="attention">{tr('Do omówienia', 'Needs attention')}</option>
					<option value="urgent">{tr('Pilne', 'Urgent')}</option>
				</select>
			</label>
			<label class="field-label md:col-span-2">
				<span>{tr('Podsumowanie', 'Summary')}</span>
				<Textarea name="summary" rows={2} />
			</label>
			<label class="field-label md:col-span-2">
				<span>{tr('Notatki', 'Notes')}</span>
				<Textarea name="notes" rows={2} />
			</label>
		</div>
	</Disclosure>
</FormModal>

<ConfirmDialog
	bind:open={asking}
	title={tr('Usunąć to badanie?', 'Delete this exam?')}
	consequence={removing
		? tr(
				`${examName(removing)}: zniknie razem z wynikami (${removing.results.length}). Tego nie da się cofnąć`,
				`${examName(removing)}: its results (${removing.results.length}) go too. This cannot be undone`
			)
		: ''}
	confirmLabel={tr('Usuń badanie', 'Delete exam')}
	tone="stop"
	onconfirm={remove}
/>

<style>
	.exams li {
		position: relative;
		display: grid;
		grid-template-columns: 4rem minmax(0, 1fr) minmax(0, 1.2fr) auto;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-4);
		margin-inline: calc(-1 * var(--sui-space-3));
		padding: var(--sui-space-2) var(--sui-space-3);
		min-block-size: 3rem;
		border-radius: var(--sui-radius-control);
	}
	.exams li + li::before {
		content: '';
		position: absolute;
		inset-inline: var(--sui-space-3);
		inset-block-start: 0;
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	a {
		position: absolute;
		inset: 0;
		border-radius: inherit;
	}
	a:focus-visible {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-inset);
	}
	a:active {
		background: var(--sui-row-pressed);
	}
	@media (hover: hover) {
		a:hover:not(:active) {
			background: var(--sui-row-hover);
		}
	}
	li > span {
		position: relative;
		pointer-events: none;
	}
	.date {
		font-variant-numeric: tabular-nums;
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-3);
	}
	.quiet {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
	}
	.covers {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	li > .delete {
		pointer-events: auto;
	}
	@media (max-width: 47.9375rem) {
		.exams li {
			grid-template-columns: 4rem minmax(0, 1fr) auto;
			align-items: baseline;
			padding-block: var(--sui-space-3);
		}
		.covers {
			grid-area: 2 / 2;
			white-space: normal;
		}
		.delete {
			grid-row: 1 / span 2;
			grid-column: 3;
			align-self: center;
		}
	}
</style>

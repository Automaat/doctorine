<script lang="ts">
	import { Link, Pill } from '@smykla-skalski/sui';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import {
		actionName,
		ingredientText,
		localDate,
		planText,
		quantity,
		type Evidence,
		type Revision
	} from '$lib/supplements';

	let {
		history,
		evidence,
		mounted
	}: {
		history: Revision[];
		evidence: Evidence[];
		/** Saved times show only in the browser, which knows the reader's calendar day. */
		mounted: boolean;
	} = $props();

	const results = $derived(new Map(evidence.map((result) => [result.id, result])));
</script>

<!--
@component
Every recorded change of one supplement, newest first. A corrected entry stays, marked as replaced.
-->
<ol role="list" class="history">
	{#each history.toReversed() as entry (entry.revision)}
		{const replaced = $derived(history[entry.revision]?.correction)}
		<li class={{ replaced }}>
			<p class="flex flex-wrap items-center gap-2">
				<strong>{formatDate(entry.effective_on)}</strong>
				{actionName(entry.action)}
				{#if entry.correction}<Pill>{tr('poprawka', 'correction')}</Pill>{/if}
				{#if replaced}<Pill>{tr('zastąpione', 'replaced')}</Pill>{/if}
			</p>
			{#if entry.plan}
				{const plan = $derived(entry.plan)}
				<p>
					{planText(plan)}{plan.b
						? `. ${tr('Pierwszy dzień A', 'First day A')} ${formatDate(plan.anchor)}`
						: ''}
				</p>
				<p class="text-secondary">
					{tr('W porcji', 'Per serving')} · {[
						plan.product.amount || plan.product.unit ? quantity(plan.product) : '',
						ingredientText(plan.components)
					]
						.filter(Boolean)
						.join(', ') || tr('nie podano', 'not recorded')}
				</p>
				{#if plan.purpose}<p class="text-secondary">
						{tr('Cel', 'Purpose')} · {plan.purpose}
					</p>{/if}
			{/if}
			{#each entry.result_ids as id (id)}
				{const result = $derived(results.get(id))}
				{#if result}
					<p>
						<Link href={`/examinations/${result.examination_id}`}
							>{result.name}, {formatDate(result.exam_date)}</Link
						>
					</p>
				{/if}
			{/each}
			{#if mounted}
				<p class="text-secondary">
					{tr('Zapisano', 'Saved')}
					<time datetime={entry.recorded_at}
						>{formatDate(localDate(new Date(entry.recorded_at)))}</time
					>
				</p>
			{/if}
		</li>
	{/each}
</ol>

<style>
	.history li {
		display: grid;
		gap: var(--sui-space-1);
		padding-block: var(--sui-space-3);
	}
	.history li:first-child {
		padding-block-start: 0;
	}
	.history li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.replaced > p {
		color: var(--sui-text-secondary);
	}
</style>

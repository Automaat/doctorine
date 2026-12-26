<script lang="ts">
	import { formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { scales } from '../journal';
	import {
		score,
		telegramContext,
		telegramReceipt,
		type Measure,
		type Rating,
		type Report
	} from './timeline';

	let { report }: { report: Report } = $props();
	const measures: Measure[] = ['energy', 'mood', 'sleepiness'];

	function clock(at: string) {
		const zone = at.endsWith('Z') ? '' : at.slice(-6);
		const time = at.slice(11, at.endsWith('Z') ? -1 : -6).replace(/\.0+$/, '');
		return `${time} UTC${zone}`;
	}

	function source(r: Rating) {
		if (r.source === 'telegram') return `Telegram · ${telegramContext(r.telegram_context)}`;
		if (r.source === 'device')
			return tr('Urządzenie · nieznany kontekst', 'Device · unknown context');
		if (r.provenance === 'routine')
			return tr('Ręcznie · regularna ocena', 'Manual · routine rating');
		if (r.provenance === 'spontaneous')
			return tr('Ręcznie · spontaniczna ocena', 'Manual · spontaneous rating');
		return tr('Ręcznie · nieznany kontekst', 'Manual · unknown context');
	}

	function change(delta?: number) {
		if (delta === undefined) return tr('Za mało porównywalnych ocen', 'Too few comparable ratings');
		if (delta === 0) return tr('Bez zmiany (0)', 'No change (0)');
		const value = delta > 0 ? `+${delta}` : delta;
		return tr(`Zmiana o ${value}`, `Change of ${value}`);
	}
</script>

{#if !report.journal_enabled}
	<p>{tr('Brak zgody na korzystanie z dziennika.', 'Journal consent is off.')}</p>
{:else}
	<div class="breakdown">
		{#if !report.telegram_reporting}
			<p>
				{tr(
					'Brak zgody na uwzględnianie ocen z Telegrama w raporcie.',
					'Telegram ratings are excluded by your consent settings.'
				)}
			</p>
		{/if}
		<p class="text-secondary">
			{tr(
				'Zmiana dotyczy pierwszej i ostatniej regularnej oceny lub odpowiedzi w ankiecie w różnych chwilach. Pokazujemy tylko zapisane oceny. Godziny z Telegrama są podane według zegara bota.',
				'Change compares the first and last routine or interview ratings at different times. Only recorded ratings are shown. Telegram times use the bot clock.'
			)}
		</p>
		{#each report.days as day (day.day)}
			<div class="date">
				<h4>{formatDate(day.day, 'weekday')}</h4>
				<dl>
					{#each measures as key (key)}
						{const readings = $derived(
							day.ratings?.filter((r) => score(r, key) !== undefined) ?? []
						)}
						<div>
							<dt>{scales()[key]}</dt>
							<dd>
								{#if readings.length}
									<p>
										{count(readings.length, ['ocena', 'oceny', 'ocen'], ['rating', 'ratings'])}
										· {change(day.changes?.[key])}
									</p>
									<ol role="list">
										{#each readings as rating, index (index)}
											<li>
												<time datetime={rating.observed_at}>{clock(rating.observed_at)}</time>
												<strong>{score(rating, key)}/5</strong>
												<span class="text-secondary">
													{source(rating)}
													{#if rating.source === 'telegram'}
														· {telegramReceipt(day.day, rating.received_at)}
													{/if}
												</span>
											</li>
										{/each}
									</ol>
								{:else}
									<span class="text-secondary">{tr('Brak oceny', 'No rating')}</span>
								{/if}
							</dd>
						</div>
					{/each}
				</dl>
			</div>
		{/each}
	</div>
{/if}

<style>
	.breakdown {
		display: grid;
		gap: var(--sui-space-3);
		font-size: var(--sui-font-size-control);
		overflow-wrap: anywhere;
	}
	.date {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
		padding-block-start: var(--sui-space-2);
	}
	h4,
	dt {
		font-weight: 600;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr));
		gap: var(--sui-space-2) var(--sui-space-4);
		margin-block-start: var(--sui-space-2);
	}
	li {
		display: flex;
		flex-wrap: wrap;
		column-gap: var(--sui-space-2);
		margin-block-start: var(--sui-space-2);
		font-variant-numeric: tabular-nums;
	}
	li span {
		flex-basis: 100%;
	}
</style>

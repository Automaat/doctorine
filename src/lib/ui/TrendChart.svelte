<script module lang="ts">
	export type TrendPoint = { date: string; value: number; flagged?: boolean };
</script>

<script lang="ts">
	import { formatDate, formatNumber } from '$lib/format';

	let {
		points,
		label,
		kind = 'line',
		band,
		format = (value) => formatNumber(value)
	}: {
		/** One value per date, oldest first. */
		points: TrendPoint[];
		/** What the chart shows, said to assistive technology. The page lists the values as text. */
		label: string;
		/** `bar` for daily sums, which start at zero. `line` for levels. */
		kind?: 'line' | 'bar';
		/** The reference range, drawn behind the values. */
		band?: { min: number | null; max: number | null };
		format?: (value: number) => string;
	} = $props();

	const height = 240;
	const top = 12;
	const foot = 28;
	const markerLimit = 60;

	let width = $state(0);
	let hovered = $state<number | null>(null);

	const time = (date: string) => Date.parse(`${date.slice(0, 10)}T00:00:00Z`);

	function steps(low: number, high: number) {
		const rough = (high - low) / 3;
		const power = 10 ** Math.floor(Math.log10(rough));
		const step = [1, 2, 2.5, 5, 10].map((n) => n * power).find((n) => n >= rough) ?? rough;
		const first = Math.ceil(low / step) * step;
		return Array.from({ length: 6 }, (_, i) => Number((first + i * step).toPrecision(12))).filter(
			(value) => value <= high
		);
	}

	const range = $derived.by(() => {
		const edges = [band?.min, band?.max].filter((edge) => edge !== null && edge !== undefined);
		const values = [...points.map(({ value }) => value), ...edges];
		if (kind === 'bar') values.push(0);
		const low = Math.min(...values);
		const high = Math.max(...values);
		const room = (high - low || Math.abs(high) || 1) * 0.1;
		return { low: kind === 'bar' ? 0 : low - room, high: high + room };
	});
	const ticks = $derived(steps(range.low, range.high));
	const start = $derived(Math.max(...ticks.map((tick) => format(tick).length), 2) * 7 + 12);
	const end = $derived(width - 12);
	const first = $derived(time(points[0]?.date ?? ''));
	const span = $derived(time(points.at(-1)?.date ?? '') - first);
	const slot = $derived(Math.max((end - start) / Math.max(span / 86_400_000 + 1, 1), 1));
	const inset = $derived(kind === 'bar' ? slot / 2 : 6);

	const x = (date: string) =>
		span
			? start + inset + ((time(date) - first) / span) * (end - start - 2 * inset)
			: (start + end) / 2;
	const y = (value: number) =>
		top + (1 - (value - range.low) / (range.high - range.low)) * (height - top - foot);

	const marks = $derived(
		points.map((point) => ({ ...point, x: x(point.date), y: y(point.value) }))
	);
	const path = $derived(marks.map((mark, i) => `${i ? 'L' : 'M'}${mark.x},${mark.y}`).join(' '));
	const dates = $derived.by(() => {
		if (!points.length) return [];
		const slots = Math.max(1, Math.min(4, Math.floor((end - start) / 110)));
		const style = span > 400 * 86_400_000 ? 'date' : 'day';
		const chosen = span
			? Array.from({ length: slots + 1 }, (_, i) =>
					new Date(first + (span * i) / slots).toISOString().slice(0, 10)
				)
			: [points[0].date];
		return [...new Set(chosen)].map((date) => ({ date, text: formatDate(date, style) }));
	});
	const active = $derived(hovered === null ? null : marks[hovered]);

	function follow(event: PointerEvent & { currentTarget: SVGSVGElement }) {
		const at = event.clientX - event.currentTarget.getBoundingClientRect().left;
		let nearest = 0;
		for (const [i, mark] of marks.entries())
			if (Math.abs(mark.x - at) < Math.abs(marks[nearest].x - at)) nearest = i;
		hovered = nearest;
	}
</script>

<!--
@component
Values over real time, so gaps between dates show as gaps. A flagged value is a red diamond, not
only a red dot. The nearest value is read out under the pointer or finger.
-->
<div class="chart" bind:clientWidth={width} style:block-size="{height}px">
	{#if width && points.length}
		<svg
			{width}
			{height}
			role="img"
			aria-label={label}
			onpointermove={follow}
			onpointerdown={follow}
			onpointerleave={() => (hovered = null)}
		>
			{#if band && (band.min !== null || band.max !== null)}
				{const upper = $derived(band.max === null ? top : y(band.max))}
				{const lower = $derived(band.min === null ? height - foot : y(band.min))}
				<rect class="band" x={start} y={upper} width={end - start} height={lower - upper} />
			{/if}
			{#each ticks as tick (tick)}
				<line class="grid" x1={start} x2={end} y1={y(tick)} y2={y(tick)} />
				<text class="axis" x={start - 8} y={y(tick)} dy="0.32em" text-anchor="end"
					>{format(tick)}</text
				>
			{/each}
			{#each dates as { date, text }, i (date)}
				<text
					class="axis"
					x={x(date)}
					y={height - 8}
					text-anchor={dates.length === 1
						? 'middle'
						: i === 0
							? 'start'
							: i === dates.length - 1
								? 'end'
								: 'middle'}>{text}</text
				>
			{/each}
			{#if active && kind === 'line'}
				<line class="cross" x1={active.x} x2={active.x} y1={top} y2={height - foot} />
			{/if}
			{#if kind === 'bar'}
				{#each marks as mark, i (mark.date)}
					<rect
						class={['bar', { dim: hovered !== null && hovered !== i }]}
						x={mark.x - Math.min(slot * 0.7, 28) / 2}
						y={mark.y}
						width={Math.min(slot * 0.7, 28)}
						height={Math.max(y(0) - mark.y, 0)}
						rx="2"
					/>
				{/each}
			{:else}
				<path class="line" d={path} />
				{#each marks as mark, i (`${mark.date}-${i}`)}
					{#if mark.flagged}
						<path class="flag" d="M{mark.x},{mark.y - 6} l6,6 l-6,6 l-6,-6 z" />
					{:else if marks.length <= markerLimit || hovered === i}
						<circle class="point" cx={mark.x} cy={mark.y} r="4" />
					{/if}
				{/each}
			{/if}
		</svg>
		{#if active}
			<div
				class="tip"
				style:left={`${Math.min(Math.max(active.x, 60), width - 60)}px`}
				style:top={`${Math.max(active.y - 12, 44)}px`}
				aria-hidden="true"
			>
				<strong>{format(active.value)}</strong>
				<span>{formatDate(active.date)}</span>
			</div>
		{/if}
	{/if}
</div>

<style>
	.chart {
		position: relative;
		inline-size: 100%;
		min-inline-size: 0;
	}
	svg {
		position: absolute;
		inset: 0;
		touch-action: pan-y;
	}
	.band {
		fill: color-mix(in srgb, var(--sui-success) 10%, transparent);
	}
	.grid {
		stroke: var(--sui-chart-grid);
	}
	.cross {
		stroke: var(--sui-border-strong);
	}
	.axis {
		fill: var(--sui-text-secondary);
		font: 400 0.75rem / 1 var(--sui-sans);
		font-variant-numeric: tabular-nums;
	}
	.line {
		fill: none;
		stroke: var(--sui-chart-ink);
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.point {
		fill: var(--sui-chart-ink);
		stroke: var(--sui-canvas);
		stroke-width: 2;
	}
	.flag {
		fill: var(--sui-danger);
		stroke: var(--sui-canvas);
		stroke-width: 2;
	}
	.bar {
		fill: var(--sui-chart-ink);
	}
	.bar.dim {
		opacity: 0.45;
	}
	.tip {
		position: absolute;
		translate: -50% -100%;
		display: grid;
		padding: var(--sui-space-1) var(--sui-space-2);
		border: var(--sui-stroke) solid var(--sui-popover-border);
		border-radius: var(--sui-radius-control);
		background: var(--sui-popover-bg);
		font-size: var(--sui-font-size-control);
		line-height: 1.25rem;
		text-align: center;
		white-space: nowrap;
		pointer-events: none;
	}
	.tip span {
		color: var(--sui-text-secondary);
	}
</style>

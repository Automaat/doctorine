<script lang="ts">
	import { formatDate } from '$lib/format';
	import { localTime, pairText, readingTime, type PressureReading } from '$lib/pressure';

	let {
		readings,
		from,
		to,
		label
	}: {
		readings: PressureReading[];
		from: string;
		to: string;
		/** What the chart shows, said to assistive technology. The page lists the values as text. */
		label: string;
	} = $props();

	const height = 240;
	const top = 12;
	const foot = 28;
	const start = 40;
	const day = 86_400_000;

	let width = $state(0);
	let hovered = $state<number | null>(null);

	const wall = (text: string) => Date.parse(`${text}Z`);
	const first = $derived(wall(`${from}T00:00:00`));
	const span = $derived(wall(`${to}T00:00:00`) + day - first);
	const end = $derived(width - 12);
	const low = $derived(
		Math.floor(Math.min(...readings.map(({ diastolic }) => diastolic)) / 20) * 20
	);
	const high = $derived(
		Math.max(Math.ceil(Math.max(...readings.map(({ systolic }) => systolic)) / 20) * 20, low + 20)
	);
	const step = $derived(high - low > 120 ? 40 : 20);
	const ticks = $derived(
		Array.from({ length: Math.floor((high - low) / step) + 1 }, (_, i) => low + i * step)
	);

	const x = (time: number) => start + 8 + ((time - first) / span) * (end - start - 16);
	const y = (value: number) => top + (1 - (value - low) / (high - low)) * (height - top - foot);

	const marks = $derived(
		readings.map((reading) => ({
			reading,
			x: x(wall(localTime(reading))),
			upper: y(reading.systolic),
			lower: y(reading.diastolic)
		}))
	);
	const dates = $derived.by(() => {
		const days = Math.round(span / day);
		const slots = Math.min(days - 1, Math.max(1, Math.min(4, Math.floor((end - start) / 110))));
		if (!slots) return [from];
		return [
			...new Set(
				Array.from({ length: slots + 1 }, (_, i) =>
					new Date(first + Math.round(((days - 1) * i) / slots) * day).toISOString().slice(0, 10)
				)
			)
		];
	});
	const active = $derived(hovered === null ? undefined : marks[hovered]);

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
Each reading as a line from its systolic to its diastolic value, over the whole chosen period, so
days without readings show as gaps. It draws no reference band, because it never judges a value.
-->
<div class="chart" bind:clientWidth={width} style:block-size="{height}px">
	{#if width && readings.length}
		<svg
			{width}
			{height}
			role="img"
			aria-label={label}
			onpointermove={follow}
			onpointerdown={follow}
			onpointerleave={() => (hovered = null)}
		>
			{#each ticks as tick (tick)}
				<line class="grid" x1={start} x2={end} y1={y(tick)} y2={y(tick)} />
				<text class="axis" x={start - 8} y={y(tick)} dy="0.32em" text-anchor="end">{tick}</text>
			{/each}
			{#each dates as date, i (date)}
				<text
					class="axis"
					x={x(wall(`${date}T12:00:00`))}
					y={height - 8}
					text-anchor={dates.length === 1
						? 'middle'
						: i === 0
							? 'start'
							: i === dates.length - 1
								? 'end'
								: 'middle'}>{formatDate(date, 'day')}</text
				>
			{/each}
			{#each marks as mark, i (mark.reading.source_id + mark.reading.profile + mark.reading.group_id)}
				<g class={{ dim: hovered !== null && hovered !== i }}>
					<line class="span" x1={mark.x} x2={mark.x} y1={mark.upper} y2={mark.lower} />
					<circle class="point" cx={mark.x} cy={mark.upper} r="4" />
					<circle class="point" cx={mark.x} cy={mark.lower} r="4" />
				</g>
			{/each}
		</svg>
		{#if active}
			<div
				class="tip"
				style:left={`${Math.min(Math.max(active.x, 72), width - 72)}px`}
				style:top={`${Math.max(active.upper - 12, 44)}px`}
				aria-hidden="true"
			>
				<strong>{pairText(active.reading.systolic, active.reading.diastolic)}</strong>
				<span>{readingTime(active.reading)}</span>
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
	.grid {
		stroke: var(--sui-chart-grid);
	}
	.axis {
		fill: var(--sui-text-secondary);
		font: 400 0.75rem / 1 var(--sui-sans);
		font-variant-numeric: tabular-nums;
	}
	.span {
		stroke: color-mix(in srgb, var(--sui-chart-ink) 40%, transparent);
		stroke-width: 4;
	}
	.point {
		fill: var(--sui-chart-ink);
		stroke: var(--sui-canvas);
		stroke-width: 2;
	}
	.dim {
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

<script lang="ts">
	import { api, ApiError } from '$lib/apiClient';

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

	type Answer = {
		message: string;
		keys?: string[];
		results?: Result[];
		events?: {
			id: number;
			revision: number;
			name: string;
			kind: string;
			effective_on: string | null;
			recorded_on: string;
		}[];
	};

	let keys = $state<string[]>([]);
	let testKey = $state('');
	let answer = $state<Answer>();
	let busy = $state(false);
	let error = $state('');
	let heading = $state('');

	async function ask(question: 'tests' | 'latest' | 'trend' | 'events') {
		busy = true;
		answer = undefined;
		error = '';
		const usesTest = question === 'latest' || question === 'trend';
		heading = usesTest ? testKey : question === 'events' ? 'Treatment history' : 'Confirmed tests';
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
				testKey = keys[0];
			} else {
				answer = response;
			}
		} catch (e) {
			keys = [];
			testKey = '';
			error =
				e instanceof ApiError && e.status === 403
					? 'Result ownership cannot be verified for this account.'
					: 'History unavailable. Please try again.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>History · Doctorine</title></svelte:head>

<div class="max-w-3xl space-y-5 text-sm wrap-anywhere">
	<header class="space-y-2">
		<h1 class="page-title">Ask about your history</h1>
		<p>
			Answers come from saved records on your Doctorine server. No external model is used. This tool
			cannot diagnose, recommend treatment or doses, or make emergency decisions.
		</p>
	</header>

	<fieldset disabled={busy} class="dashboard-panel min-w-0 space-y-4">
		<legend class="sr-only">Choose a history question</legend>
		<div class="flex flex-wrap gap-2">
			<button class="btn min-h-11 preset-tonal-primary" onclick={() => ask('tests')}
				>Choose a test</button
			>
			<button
				class="btn min-h-11 preset-tonal-primary whitespace-normal"
				onclick={() => ask('events')}
			>
				What treatment events were recorded recently?
			</button>
		</div>
		{#if keys.length}
			<label class="label">
				<span>Confirmed test</span>
				<select class="select w-full" bind:value={testKey} onchange={() => (answer = undefined)}>
					{#each keys as key}
						<option value={key}>{key}</option>
					{/each}
				</select>
			</label>
			<div class="flex flex-wrap gap-2">
				<button
					class="btn min-h-11 preset-filled-primary whitespace-normal"
					onclick={() => ask('latest')}>What was my latest result?</button
				>
				<button
					class="btn min-h-11 preset-filled-primary whitespace-normal"
					onclick={() => ask('trend')}>How did the last two results compare?</button
				>
			</div>
		{/if}
	</fieldset>

	{#if error}<p role="alert">{error}</p>{/if}
	<div aria-live="polite">
		{#if busy}
			<p>Checking records…</p>
		{:else if answer}
			<section class="dashboard-panel space-y-3">
				<h2 class="section-title">{heading}</h2>
				<p>{answer.message}</p>
				{#each answer.results ?? [] as result}
					<article class="space-y-1 rounded-md bg-surface-50 p-3">
						<p class="font-semibold tabular-nums">
							{result.date} ·
							{#if result.number !== undefined}
								{result.prefix}{result.number}
							{:else}
								<bdi>{result.text || 'Value missing'}</bdi>
							{/if}
							<bdi>{result.unit}</bdi>
						</p>
						{#if result.number !== undefined && result.text}
							<p>Recorded text: <bdi>{result.text}</bdi></p>
						{/if}
						<p>
							Exam #{result.exam_id} · Result #{result.id}
							{#if result.page}
								· {result.document_id ? `Document #${result.document_id}` : 'Document unavailable'},
								page {result.page}
							{:else}
								· No source page recorded
							{/if}
						</p>
					</article>
				{/each}
				{#each answer.events ?? [] as event}
					<article class="space-y-1 rounded-md bg-surface-50 p-3">
						<p class="font-semibold">
							{event.effective_on ?? 'Effective date unknown'} · {event.kind} ·
							<bdi>{event.name}</bdi>
						</p>
						<p>Event #{event.id} · Revision {event.revision} · Recorded {event.recorded_on} UTC</p>
					</article>
				{/each}
			</section>
		{/if}
	</div>
</div>

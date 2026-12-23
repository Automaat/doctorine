<script lang="ts">
	import { scales } from './journal';

	let {
		field,
		label = scales[field],
		value = $bindable(),
		required = false
	}: {
		field: string;
		label?: string;
		value?: number;
		required?: boolean;
	} = $props();

	const anchors: Record<string, [string, string]> = {
		energy: ['brak energii', 'bardzo dużo energii'],
		sleepiness: ['brak senności', 'bardzo duża senność'],
		mood: ['bardzo zły nastrój', 'bardzo dobry nastrój'],
		morning_rest: ['brak poczucia wypoczęcia', 'pełne wypoczęcie'],
		interest: ['brak zainteresowania', 'bardzo duże zainteresowanie'],
		desire_to_act: ['brak chęci', 'bardzo duża chęć'],
		initiation_difficulty: ['bez trudności', 'bardzo duża trudność'],
		pleasure: ['brak przyjemności', 'bardzo duża przyjemność'],
		focus: ['brak skupienia', 'pełne skupienie'],
		overload: ['brak przeciążenia', 'bardzo duże przeciążenie'],
		day_rating: ['bardzo zły dzień', 'bardzo dobry dzień'],
		libido: ['brak ochoty', 'bardzo duża ochota'],
		intensity: ['bardzo małe nasilenie', 'bardzo duże nasilenie'],
		recovery: ['brak regeneracji', 'pełna regeneracja']
	};
	const range = $derived(anchors[field]);
</script>

<label class="field-label">
	{label}
	<select class="native-field" {required} bind:value>
		<option value={undefined}>{required ? 'Wybierz ocenę' : 'Pomiń'}</option>
		<option value={1}>1 · {range[0]}</option>
		<option value={2}>2</option>
		<option value={3}>3</option>
		<option value={4}>4</option>
		<option value={5}>5 · {range[1]}</option>
	</select>
</label>

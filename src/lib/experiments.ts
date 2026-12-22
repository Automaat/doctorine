export const habits = {
	walk: 'Walk for 10 minutes after lunch',
	screens: 'Put screens away 30 minutes before bed',
	reading: 'Read for 15 minutes before bed',
	daylight: 'Spend 15 minutes outdoors in the morning',
	wind_down: 'Start winding down at the same time each evening',
	ventilation: 'Air the bedroom for 10 minutes before bed',
	co2: 'Check bedroom CO₂ before bed and air the room if needed',
	cycle: 'Take an easy 10-minute bike ride after lunch',
	stretch: 'Do five minutes of gentle seated stretches',
	yogurt: 'Move your usual dairy yogurt snack to mid-morning',
	caffeine: 'Finish your usual caffeinated drinks by noon',
	alcohol_free: 'Choose an alcohol-free drink with dinner'
};

export interface Preset {
	habit: keyof typeof habits;
	reason: string;
}

export const outcomes = {
	energy: 'Morning energy',
	focus: 'Focus',
	mood: 'Mood'
};

export interface DiaryEntry {
	score: number;
	adhered: boolean;
	confounder: string;
	secondary: number | null;
}

interface Comparison {
	weeks: { count: number; mean: number | null }[];
	difference: number | null;
	conclusion: string;
	reason: string;
}

export interface Experiment {
	id: number;
	version: number;
	plan: {
		habit: keyof typeof habits;
		outcome: keyof typeof outcomes;
		threshold: number;
		previous_day: boolean;
		time_zone: string;
		start_on: string;
		order: 'ABBA' | 'BAAB';
	};
	today: string;
	last_due: string;
	end_on: string;
	complete: boolean;
	stopped_on: string;
	decision: 'keep' | 'drop' | 'repeat' | '';
	entries: Record<string, DiaryEntry>;
	all: Comparison;
	unflagged: Comparison;
}

export function dayOfPlan(start: string, offset: number) {
	const day = new Date(start + 'T00:00:00Z');
	day.setUTCDate(day.getUTCDate() + offset);
	return day.toISOString().slice(0, 10);
}

export function experimentDays(plan: Experiment['plan']) {
	return Array.from({ length: 28 }, (_, i) => ({
		date: dayOfPlan(plan.start_on, i),
		group: plan.order[Math.floor(i / 7)]
	}));
}

export function formatScore(score: number | null) {
	return score === null ? '—' : score.toFixed(2);
}

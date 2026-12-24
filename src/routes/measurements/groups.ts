import { tr } from '$lib/i18n';
import { measurements, type Measurement } from './history';

/** The measurements as a reader looks for them, the everyday ones first in each group. */
export function groups(): { title: string; items: Measurement[] }[] {
	const layout: [title: string, metrics: string[]][] = [
		[
			tr('Sen', 'Sleep'),
			[
				'sleep',
				'sleep_score',
				'sleep_awake',
				'sleep_awakenings',
				'sleep_respiration',
				'sleep_stress'
			]
		],
		[tr('Serce', 'Heart'), ['resting_heart_rate', 'hrv', 'sleep_heart_rate']],
		[
			tr('Ruch', 'Movement'),
			[
				'steps',
				'distance',
				'active_energy',
				'session',
				'moderate_intensity',
				'vigorous_intensity',
				'sedentary_time'
			]
		],
		[
			tr('Stres i energia', 'Stress and energy'),
			[
				'body_battery',
				'body_battery_high',
				'body_battery_low',
				'body_battery_charged',
				'body_battery_drained',
				'stress',
				'stress_max',
				'stress_time',
				'stress_rest'
			]
		],
		[
			tr('Skład ciała', 'Body composition'),
			[
				'weight',
				'body_fat',
				'skeletal_muscle_mass',
				'fat_mass',
				'fat_free_mass',
				'body_water',
				'bone_mass',
				'bmi'
			]
		]
	];
	return layout.map(([title, metrics]) => ({
		title,
		items: metrics
			.map((metric) => measurements.find(([key]) => key === metric))
			.filter((found) => found !== undefined)
	}));
}

/** Names a workout type the watch recorded. */
export function activityName(category: string | undefined): string {
	const names: Record<string, string> = {
		running: tr('bieganie', 'running'),
		walking: tr('spacer', 'walking'),
		cycling: tr('rower', 'cycling'),
		swimming: tr('pływanie', 'swimming'),
		hiking: tr('wędrówka', 'hiking'),
		strength_training: tr('trening siłowy', 'strength training'),
		yoga: tr('joga', 'yoga'),
		cardio: tr('kardio', 'cardio'),
		rowing: tr('wioślarstwo', 'rowing'),
		elliptical: tr('orbitrek', 'elliptical'),
		skiing: tr('narty', 'skiing'),
		multisport: tr('kilka dyscyplin', 'multisport')
	};
	return names[category ?? ''] ?? tr('rodzaj nieznany', 'type unknown');
}

/** Says how a value came to be. A plain reading and a typed one need no remark. */
export function qualityName(quality: string): string {
	const names: Record<string, string> = {
		derived: tr('wyliczone', 'calculated'),
		partial: tr('niepełne dane', 'partial data')
	};
	return names[quality] ?? '';
}

import { formatMinutes, formatNumber, missing } from './format';
import { tr } from './i18n';

/** Names a device measurement in the reader's language. Unknown metrics keep their key. */
export function metricName(metric: string, definition = ''): string {
	if (metric === 'hrv' && definition === 'rmssd') return 'HRV · RMSSD';
	if (metric === 'hrv' && definition === 'sdnn') return 'HRV · SDNN';
	const names: Record<string, string> = {
		weight: tr('Masa ciała', 'Weight'),
		steps: tr('Kroki', 'Steps'),
		distance: tr('Dystans', 'Distance'),
		active_energy: tr('Aktywne kalorie', 'Active energy'),
		session: tr('Trening', 'Training'),
		moderate_intensity: tr('Umiarkowany wysiłek', 'Moderate intensity'),
		vigorous_intensity: tr('Intensywny wysiłek', 'Vigorous intensity'),
		sedentary_time: tr('Czas siedzący', 'Sedentary time'),
		resting_heart_rate: tr('Tętno spoczynkowe', 'Resting heart rate'),
		hrv: tr('HRV w nocy', 'Overnight HRV'),
		stress: tr('Średni stres', 'Average stress'),
		stress_max: tr('Najwyższy stres', 'Maximum stress'),
		stress_time: tr('Czas w stresie', 'Time under stress'),
		stress_rest: tr('Czas odprężenia', 'Rest time'),
		body_battery: tr('Body Battery rano', 'Body Battery at wake'),
		body_battery_high: tr('Najwyższe Body Battery', 'Body Battery high'),
		body_battery_low: tr('Najniższe Body Battery', 'Body Battery low'),
		body_battery_charged: tr('Body Battery · doładowano', 'Body Battery charged'),
		body_battery_drained: tr('Body Battery · zużyto', 'Body Battery drained'),
		sleep: tr('Sen', 'Sleep'),
		sleep_score: tr('Ocena snu', 'Sleep score'),
		sleep_awake: tr('Czas wybudzenia', 'Time awake'),
		sleep_awakenings: tr('Wybudzenia', 'Awakenings'),
		sleep_heart_rate: tr('Tętno we śnie', 'Sleep heart rate'),
		sleep_respiration: tr('Oddech we śnie', 'Sleep respiration'),
		sleep_stress: tr('Stres we śnie', 'Sleep stress'),
		body_fat: tr('Tkanka tłuszczowa', 'Body fat'),
		body_water: tr('Woda w organizmie', 'Body water'),
		bmi: 'BMI',
		skeletal_muscle_mass: tr('Mięśnie szkieletowe', 'Skeletal muscle'),
		bone_mass: tr('Masa kostna', 'Bone mass'),
		fat_mass: tr('Masa tłuszczu', 'Fat mass'),
		fat_free_mass: tr('Masa beztłuszczowa', 'Fat-free mass'),
		training_moving: tr('Czas w ruchu', 'Moving time'),
		training_elapsed: tr('Czas całkowity', 'Elapsed time'),
		training_aerobic_effect: tr('Efekt aerobowy', 'Aerobic effect'),
		training_anaerobic_effect: tr('Efekt beztlenowy', 'Anaerobic effect'),
		co2: 'CO₂'
	};
	return names[metric] ?? metric;
}

/** Names where a reading came from. Profiles and identifiers stay out of the interface. */
export function sourceName(source: string): string {
	const names: Record<string, string> = {
		manual: tr('wpisane ręcznie', 'added by hand'),
		doctorine: 'Doctorine',
		telegram: 'Telegram',
		device: tr('urządzenie', 'device'),
		healthkit: 'Apple Health',
		'garmin-personal': 'Garmin',
		'health-auto-export': 'Health Auto Export',
		'home-assistant': 'Home Assistant',
		withings: 'Withings',
		open_meteo: 'Open-Meteo'
	};
	return names[source] ?? source;
}

/** Prints the unit a reader sees. Counts, scores and points stand on their own. */
export function unitName(unit: string): string {
	const units: Record<string, string> = {
		count: '',
		score: '',
		points: '',
		percent: '%',
		'kg/m2': 'kg/m²',
		bpm: tr('ud./min', 'bpm'),
		brpm: tr('odd./min', 'br/min')
	};
	return units[unit] ?? unit;
}

/** Splits a measurement into its figure and unit. Minutes become hours, metres kilometres. */
export function measure(value: number | null, unit: string): { figure: string; unit: string } {
	if (value === null) return { figure: missing, unit: '' };
	if (unit === 'min') return { figure: formatMinutes(value), unit: '' };
	if (unit === 'm') {
		return { figure: formatNumber(value / 1000, { maximumFractionDigits: 1 }), unit: 'km' };
	}
	const digits = ['count', 'bpm', 'ms', 'score', 'points', 'kcal'].includes(unit) ? 0 : 1;
	return {
		figure: formatNumber(value, { maximumFractionDigits: digits }),
		unit: unitName(unit)
	};
}

export function measureText(value: number | null, unit: string): string {
	const text = measure(value, unit);
	return text.unit ? `${text.figure} ${text.unit}` : text.figure;
}

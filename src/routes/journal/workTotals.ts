export interface WorkDay {
	day: string;
	coverage?: 'partial' | 'complete';
	withdrawn?: boolean;
	values?: Record<string, number>;
}

export function workRange(day: string) {
	const start = new Date(day + 'T00:00:00Z');
	start.setUTCDate(start.getUTCDate() - 30);
	const from = start.getUTCFullYear() < 1 ? '0001-01-01' : start.toISOString().slice(0, 10);
	return { family: 'work', from, to: day };
}

export function observedStreak(days: WorkDay[], day: string) {
	const byDay = new Map(days.map((row) => [row.day, row]));
	const date = new Date(day + 'T00:00:00Z');
	let count = 0;
	while (count < 31) {
		const row = byDay.get(date.toISOString().slice(0, 10));
		const active = row?.values?.active_seconds;
		if (row?.withdrawn || active === undefined) return count || null;
		if (active < 8 * 3600) return count || (row?.coverage === 'complete' ? 0 : null);
		count++;
		date.setUTCDate(date.getUTCDate() - 1);
	}
	return count;
}

function clock(seconds: number) {
	return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
		.map((part) => String(part).padStart(2, '0'))
		.join(':');
}

export function workMetrics(row: WorkDay) {
	const labels = {
		start_second: 'Start',
		finish_second: 'Finish',
		active_seconds: 'Active',
		longest_seconds: 'Longest session',
		breaks: 'Breaks',
		switches: 'App switches',
		coding_seconds: 'Coding',
		evening_seconds: 'Evening',
		editing_seconds: 'Photo editing',
		hobby_seconds: 'Hobbies'
	};
	return Object.entries(labels).map(([field, label]) => {
		const value = row.values?.[field];
		if (value === undefined) return [label, 'Unavailable'];
		return [label, field === 'breaks' || field === 'switches' ? String(value) : clock(value)];
	});
}

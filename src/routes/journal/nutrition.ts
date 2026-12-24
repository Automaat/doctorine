export const nutrients = [
	{
		name: 'Energy',
		key: 'energy_kcal',
		unit: 'kcal',
		limit: 50000,
		header: 'Energy (kcal)',
		factor: 1
	},
	{
		name: 'Protein',
		key: 'protein_mg',
		unit: 'mg',
		limit: 2000000,
		header: 'Protein (g)',
		factor: 1000
	},
	{ name: 'Iron', key: 'iron_ug', unit: 'µg', limit: 1000000, header: 'Iron (mg)', factor: 1000 },
	{
		name: 'Calcium',
		key: 'calcium_mg',
		unit: 'mg',
		limit: 50000,
		header: 'Calcium (mg)',
		factor: 1
	},
	{
		name: 'Vitamin D',
		key: 'vitamin_d_ug',
		unit: 'µg',
		limit: 10000,
		header: 'Vitamin D (IU)',
		factor: 1
	}
] as const;

type Key = (typeof nutrients)[number]['key'];
type Values = Partial<Record<Key, number>>;
export type Totals = {
	family: 'nutrition';
	day: string;
	revision: number;
	offset_minutes: number;
	coverage: 'partial' | 'complete';
	values: Values;
};
export type Saved =
	Totals | { family: 'nutrition'; day: string; revision: number; withdrawn: true };

// Only known food categories qualify. Custom and uncategorized rows may contain supplements.
const foods = new Set([
	'Baked Products',
	'Beef Products',
	'Beverages',
	'Breakfast Cereals',
	'Cereal Grains and Pasta',
	'Dairy and Egg Products',
	'Fast Foods',
	'Fats and Oils',
	'Finfish and Shellfish Products',
	'Fruits and Fruit Juices',
	'Lamb, Veal, and Game Products',
	'Legumes and Legume Products',
	'Meals, Entrees, and Sidedishes',
	'Nut and Seed Products',
	'Pork Products',
	'Poultry Products',
	'Sausages and Luncheon Meats',
	'Snacks',
	'Soups, Sauces, and Gravies',
	'Spices and Herbs',
	'Sweets',
	'Vegetables and Vegetable Products'
]);

function* csv(text: string) {
	const cell = /(?:"((?:[^"]|"")*)"|([^",\r\n]*))(,|\r?\n|$)/y;
	let row: string[] = [];
	while (cell.lastIndex < text.length) {
		const match = cell.exec(text);
		if (!match || row.length >= 256) throw new Error('Invalid servings CSV');
		row.push((match[1]?.replaceAll('""', '"') ?? match[2]).trim());
		if (match[3] === ',') {
			if (cell.lastIndex < text.length) continue;
			row.push('');
		}
		if (row.length > 1 || row[0]) yield row;
		row = [];
	}
}

// Sum exact millionths of the source unit before rounding the converted total once.
function dailyValue(rows: string[][], headers: string[], field: (typeof nutrients)[number]) {
	const index = headers.indexOf(field.header);
	if (index < 0) {
		return headers.some((h) => h.startsWith(field.name + ' ('))
			? 'Unsupported unit'
			: 'Missing column';
	}
	let sum = 0n;
	for (const row of rows) {
		const amount = row[index];
		if (amount === '') return 'Missing serving value';
		if (!/^\d{1,12}(?:\.\d{1,6})?$/.test(amount)) return 'Invalid quantity';
		const [whole, fraction = ''] = amount.split('.');
		sum += BigInt(whole + fraction.padEnd(6, '0'));
	}
	const divisor = field.key === 'vitamin_d_ug' ? 40000000n : 1000000n;
	const rounded = Number((sum * BigInt(field.factor) + divisor / 2n) / divisor);
	if (rounded === 0 && sum > 0n) return 'Below rounding threshold';
	return rounded > field.limit ? 'Outside sync range' : rounded;
}

export function previewServings(text: string, day: string) {
	const midnight = new Date(day + 'T00:00:00');
	if (Number.isNaN(midnight.valueOf()) || midnight.getDate() !== Number(day.slice(-2))) {
		throw new Error('Invalid local day');
	}
	const records = csv(text.replace(/^\uFEFF/, ''));
	const headers = records.next().value;
	if (
		!headers ||
		new Set(headers).size !== headers.length ||
		!['Day', 'Category', 'Food Name', 'Amount'].every((name) => headers.includes(name))
	) {
		throw new Error('Expected Cronometer Servings');
	}
	const date = headers.indexOf('Day');
	const category = headers.indexOf('Category');
	const rows: string[][] = [];
	let excluded = 0;
	let supplements = 0;
	for (const row of records) {
		if (row.length !== headers.length || !/^\d{4}-\d{2}-\d{2}$/.test(row[date])) {
			throw new Error('Invalid servings row');
		}
		if (row[date] !== day) continue;
		if (foods.has(row[category])) rows.push(row);
		else if (/^supplements?$/i.test(row[category])) supplements++;
		else excluded++;
	}
	const values: Values = {};
	const missing: Partial<Record<Key, string>> = {};
	for (const field of nutrients) {
		const result = rows.length ? dailyValue(rows, headers, field) : 'No dietary servings';
		if (typeof result === 'number') values[field.key] = result;
		else missing[field.key] = result;
	}
	return {
		day,
		offset: -midnight.getTimezoneOffset() || 0,
		count: rows.length,
		supplements,
		excluded,
		values,
		missing,
		available: Object.keys(values).length > 0
	};
}

export type Preview = ReturnType<typeof previewServings>;

export function replacement(preview: Preview, saved?: Saved): Totals | undefined {
	if (!preview.available || (saved && ('withdrawn' in saved || saved.day !== preview.day))) return;
	// A Servings export cannot attest that logging covered the whole day.
	if (
		saved &&
		saved.coverage === 'partial' &&
		saved.offset_minutes === preview.offset &&
		nutrients.every(({ key }) => preview.values[key] === saved.values[key])
	)
		return;
	return {
		family: 'nutrition',
		day: preview.day,
		revision: (saved?.revision ?? 0) + 1,
		offset_minutes: preview.offset,
		coverage: 'partial',
		values: preview.values
	};
}

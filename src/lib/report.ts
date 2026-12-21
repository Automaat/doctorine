export interface Candidate {
	page: number;
	name: string;
	key: string;
	value: string;
	unit: string;
	reference: string;
	original: string;
	uncertain: boolean;
	confirmed: boolean;
}

export function markerKey(name: string) {
	return name
		.toLowerCase()
		.replaceAll('ł', 'l')
		.normalize('NFD')
		.replace(/[\u0300-\u036f]/g, '')
		.replace(/[^a-z0-9]+/g, '_')
		.replace(/^_+|_+$/g, '');
}

export function emptyCandidate(page: number): Candidate {
	return {
		page,
		name: '',
		key: '',
		value: '',
		unit: '',
		reference: '',
		original: '',
		uncertain: true,
		confirmed: false
	};
}

const measurement = /^(<=|>=|<|>|≤|≥)?\s*(-?\d+(?:[.,]\d+)?)$/;
const rowPattern =
	/^([\p{L}][\p{L}\d ().%/_+-]*?)\s+(?:[↑↓]\s+)?((?:<=|>=|<|>|≤|≥)?\s*-?\d+(?:[.,]\d+)?)\s+(?:[↑↓HL]\s+)?([^\s]+)(?:\s+(.+))?$/u;
const interval = /^(-?\d+(?:[.,]\d+)?)\s*[-–—]\s*(-?\d+(?:[.,]\d+)?)$/;

export function parsePage(text: string, page: number, ocr: boolean) {
	const rows: Candidate[] = [];
	const dates = new Set<string>();
	for (const source of text.split(/\r?\n/)) {
		if (source.length > 512) continue;
		const line = source.trim().replace(/\s+/g, ' ');
		const date = line.match(
			/(?:data (?:i godzina )?(?:pobrania|badania|wykonania)|pobrano)\s*:?\s*(\d{2,4})[./-](\d{2})[./-](\d{2,4})\b/i
		);
		if (date) {
			const [, a, m, b] = date;
			const iso = (a.length === 4 ? [a, m, b] : [b, m, a]).join('-');
			if (
				/^\d{4}-\d\d-\d\d$/.test(iso) &&
				Number.isFinite(Date.parse(iso)) &&
				new Date(iso).toISOString().startsWith(iso)
			)
				dates.add(iso);
			continue;
		}
		const match = line.match(rowPattern);
		if (!match || rows.length >= 100) continue;
		const [, name, value, unit, range] = match;
		if (!/[\p{L}%]/u.test(unit) || /^(pesel|pacjent|nr |telefon|adres|data )/i.test(name)) continue;
		const recognised = range && (interval.test(range) || range.match(measurement)?.[1]);
		rows.push({
			...emptyCandidate(page),
			name,
			key: markerKey(name),
			value,
			unit,
			reference: recognised ? range : '',
			original: line,
			uncertain: ocr || !recognised || / [HL]$/.test(name)
		});
	}
	return { rows, date: dates.size === 1 ? [...dates][0] : '' };
}

export function confirmedResults(rows: Candidate[]) {
	const keys = new Set<string>();
	return rows
		.filter((row) => row.confirmed)
		.map((row) => {
			const name = row.name.trim();
			const test_key = row.key.trim();
			if (!name || !/^[a-z0-9_]{1,120}$/.test(test_key))
				throw new Error('Check the analyte and key for each selected result.');
			if (keys.has(test_key))
				throw new Error('Duplicate key ' + test_key + '. Select only one result per analyte.');
			keys.add(test_key);
			const value = row.value.trim().match(measurement);
			if (!value) throw new Error('Check the numeric value for ' + name + '.');
			const reference = row.reference.trim();
			const bounds = reference.match(interval);
			if (reference && !bounds && !reference.match(measurement)?.[1])
				throw new Error('Use a range such as 0–5 or <5 for ' + name + '.');
			if (bounds && Number(bounds[1].replace(',', '.')) > Number(bounds[2].replace(',', '.')))
				throw new Error('Check the reference range for ' + name + '.');
			return {
				page: row.page,
				confirmed: true,
				name,
				test_key,
				unit: row.unit.trim() || null,
				value: row.value.trim(),
				reference
			};
		});
}

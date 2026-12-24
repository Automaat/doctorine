import { tr } from './i18n';
import { markerKey } from './markers';

/** Why a row needs a closer look: read off a scan, a flag stuck to its name, or an unread range. */
export type Doubt = 'scan' | 'name' | 'range';

export interface Candidate {
	page: number;
	name: string;
	key: string;
	value: string;
	unit: string;
	reference: string;
	original: string;
	uncertain: boolean;
	doubt: Doubt | null;
	confirmed: boolean;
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
		doubt: null,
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
		const doubt = ocr ? 'scan' : / [HL]$/.test(name) ? 'name' : recognised ? null : 'range';
		rows.push({
			...emptyCandidate(page),
			name,
			key: markerKey(name),
			value,
			unit,
			reference: recognised ? range : '',
			original: line,
			uncertain: doubt !== null,
			doubt
		});
	}
	return { rows, date: dates.size === 1 ? [...dates][0] : '' };
}

/** Says in plain words what to check on a row the parser is unsure about. */
export function doubtText(doubt: Doubt): string {
	const texts: Record<Doubt, string> = {
		scan: tr(
			'Odczytane z obrazu, więc cyfry mogą się różnić od oryginału',
			'Read from an image, so digits may differ from the original'
		),
		name: tr(
			'Litera H lub L na końcu nazwy może oznaczać wynik poza normą, a nie część nazwy',
			'The H or L after the name may mean out of range, not a part of the name'
		),
		range: tr(
			'Nie udało się odczytać normy. Wpisz ją, jeśli jest w oryginale',
			'The range could not be read. Type it in if the original has one'
		)
	};
	return texts[doubt];
}

export function confirmedResults(rows: Candidate[]) {
	const keys = new Set<string>();
	return rows
		.filter((row) => row.confirmed)
		.map((row) => {
			const name = row.name.trim();
			const test_key = row.key.trim();
			if (!name || !/^[a-z0-9_]{1,120}$/.test(test_key))
				throw new Error(
					tr(
						'Sprawdź nazwę i klucz każdego zaznaczonego wyniku',
						'Check the name and history key of each selected result'
					)
				);
			if (keys.has(test_key))
				throw new Error(
					tr(
						`Zaznaczono dwa wyniki „${name}”. Zostaw jeden`,
						`Duplicate “${name}”. Keep only one of the two`
					)
				);
			keys.add(test_key);
			const value = row.value.trim().match(measurement);
			if (!value)
				throw new Error(
					tr(
						`Sprawdź wartość: ${name}. Potrzebna jest liczba`,
						`Check the value of ${name}. It must be a number`
					)
				);
			const reference = row.reference.trim();
			const bounds = reference.match(interval);
			if (reference && !bounds && !reference.match(measurement)?.[1])
				throw new Error(
					tr(`Wpisz normę jako 0–5 albo <5: ${name}`, `Use a range such as 0–5 or <5 for ${name}`)
				);
			if (bounds && Number(bounds[1].replace(',', '.')) > Number(bounds[2].replace(',', '.')))
				throw new Error(
					tr(
						`Sprawdź normę: ${name}. Pierwsza liczba jest większa od drugiej`,
						`Check the range of ${name}. Its first number is larger than the second`
					)
				);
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

import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import { serverText } from './serverText';

const backend = 'backend-go/internal';

/** Only programs call these routes, so their messages never reach a person's screen. */
const machine = /^(garmin|healthexport|metrics|server)$/;
const machineTexts = new Set([
	'Send uncompressed JSON',
	'Reduce the batch size',
	'Invalid sync batch',
	'Invalid HealthKit batch',
	'Include document_id or set it to null for no document',
	'Telegram delivery uncertain',
	'Retry-After'
]);

/** Polish texts for Telegram and comparisons, SQL, and texts joined with a number or a list. */
const outside =
	/[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ]|^(SELECT|INSERT|UPDATE|DELETE|WITH) |^(Energia|Oznacz) |[(:] ?$|^Week /;

function sources(folder: string): string[] {
	return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
		const file = path.join(folder, entry.name);
		if (entry.isDirectory()) return machine.test(entry.name) ? [] : sources(file);
		return file.endsWith('.go') && !file.endsWith('_test.go') ? [readFileSync(file, 'utf8')] : [];
	});
}

const code = sources(backend).join('\n');

describe('server messages', () => {
	it('have a Polish version wherever a reader can see them', () => {
		document.documentElement.lang = 'pl';
		const details = [...code.matchAll(/WriteDetailError\([^\n]*?"([^"\n]+)"\)/g)]
			.map(([, text]) => text)
			.filter((text) => !machineTexts.has(text));
		const indirect = [
			...code.matchAll(
				/(?:errors\.New\(|return [^"\n]*|(?:detail|Message|Reason|Conclusion|Warning) :?= )"([A-Z][^"\n]{8,})"/g
			)
		]
			.map(([, text]) => text)
			.filter((text) => !outside.test(text) && !machineTexts.has(text));
		expect(indirect.length).toBeGreaterThan(60);
		details.push(...indirect);
		expect(details.length).toBeGreaterThan(150);
		expect([...new Set(details)].filter((text) => serverText(text) === text)).toEqual([]);
	});

	it('have an English version for every comparison text', () => {
		const journal = ['comparisons', 'life_comparisons', 'comparison_estimate', 'comparison_store']
			.map((name) => readFileSync(`${backend}/journal/${name}.go`, 'utf8'))
			.join('\n');
		const texts = [...journal.matchAll(/"([^"\n]*[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ][^"\n]*)"/g)]
			.map(([, text]) => text)
			.filter((text) => !text.startsWith(' '));
		expect(texts.length).toBeGreaterThan(60);
		expect([...new Set(texts)].filter((text) => serverText(text) === text)).toEqual([]);
	});

	it('leave unknown text alone', () => {
		expect(serverText('Ferrytyna')).toBe('Ferrytyna');
	});

	it('translate the reason inside a message that asks for a reload', () => {
		document.documentElement.lang = 'pl';
		expect(
			serverText('Cycling requires an endurance goal. Reload to see available routines.')
		).toBe('Rower wymaga celu „wytrzymałość”. Odśwież stronę, aby zobaczyć dostępne nawyki.');
	});
});

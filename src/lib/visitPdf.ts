import fontkit from '@pdf-lib/fontkit';
import { PageSizes, PDFDocument, rgb } from 'pdf-lib';
import fontUrl from 'dejavu-fonts-ttf/ttf/DejaVuSans.ttf?url';
import { tr } from './i18n';
import { visitDate, type Section } from './visit';

export class LayoutError extends Error {}

export async function visitPdf(
	from: string,
	to: string,
	sections: Section[],
	fontBytes?: Uint8Array
) {
	const doc = await PDFDocument.create();
	doc.registerFontkit(fontkit);
	const bytes = fontBytes ?? (await (await fetch(fontUrl)).arrayBuffer());
	const font = await doc.embedFont(bytes, { subset: true, features: { liga: false } });
	const supported = new Set(font.getCharacterSet());
	const page = doc.addPage(PageSizes.A4);
	const { width, height } = page.getSize();
	const left = 36,
		right = width - left;
	const ink = rgb(0.08, 0.14, 0.21),
		accent = rgb(0.03, 0.32, 0.34),
		muted = rgb(0.26, 0.32, 0.4);
	const rule = rgb(0.76, 0.81, 0.82);
	function line(y: number) {
		page.drawLine({ start: { x: left, y }, end: { x: right, y }, thickness: 0.7, color: rule });
	}
	function text(value: string, x: number, y: number, size: number, color = ink) {
		page.drawText(value, { x, y, size, color, font });
	}
	function end(value: string, y: number, size: number) {
		text(value, right - font.widthOfTextAtSize(value, size), y, size, muted);
	}
	text('Podsumowanie wizyty', left, height - 55, 19);
	end('DOCTORINE', height - 53, 10);
	text('Okres: ' + visitDate(from) + ' – ' + visitDate(to), left, height - 76, 10, muted);
	line(height - 90);
	let y = height - 112;
	const body = 10;
	function checkSpace() {
		if (y < 68)
			throw new LayoutError(
				tr(
					'Wybór nie mieści się na jednej stronie A4. Skróć okres albo odznacz część pozycji.',
					'This selection exceeds one A4 page. Shorten the period or untick some entries.'
				)
			);
	}
	function writeRow(raw: string) {
		const clean = raw.normalize('NFC').trim().replace(/\s+/gu, ' ');
		if ([...clean].some((c) => !supported.has(c.codePointAt(0)!)))
			throw new LayoutError(
				tr(
					'PDF nie umie pokazać jednego ze znaków. Zmień tekst pytania albo odznacz tę pozycję.',
					'The PDF cannot show one selected character. Edit the text or untick that entry.'
				)
			);
		let current = '';
		for (const word of clean.split(' ')) {
			const next = current ? current + ' ' + word : word;
			if (font.widthOfTextAtSize(next, body) <= right - left - 10) {
				current = next;
				continue;
			}
			if (font.widthOfTextAtSize(word, body) > right - left - 10)
				throw new LayoutError(
					tr(
						'Jedno słowo jest szersze niż strona. Skróć je albo odznacz tę pozycję.',
						'A word is wider than the page. Edit the text or untick that entry.'
					)
				);
			checkSpace();
			text(current, left + 10, y, body);
			y -= 14;
			current = word;
		}
		checkSpace();
		text(current, left + 10, y, body);
		y -= 17;
	}
	if (!sections.length) writeRow('Brak wybranych danych.');
	for (const section of sections) {
		checkSpace();
		const count = section.id === 'pressure' ? '' : ' (' + section.rows.length + ')';
		text(section.title + count, left, y, 12, accent);
		y -= 18;
		for (const row of section.rows) writeRow(row.text);
		y -= 8;
	}
	line(53);
	text('Dane wybrane przez użytkownika', left, 36, 9, muted);
	end('1 / 1', 36, 9);
	return doc.save();
}

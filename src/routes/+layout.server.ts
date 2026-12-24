import type { Locale } from '$lib/i18n';
import type { LayoutServerLoad } from './$types';

export const load: LayoutServerLoad = ({
	locals
}): { user: App.Locals['user']; locale?: Locale } => {
	return { user: locals.user, locale: locals.locale };
};

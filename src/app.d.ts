declare global {
	namespace App {
		interface Error {
			message: string;
			stack?: string;
		}
		interface Locals {
			user: { id: number; username: string; name: string; isAdmin: boolean } | null;
			locale: import('$lib/i18n').Locale;
		}
	}
}

export {};

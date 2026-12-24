import { beforeEach } from 'vitest';

/** Tests read English unless they choose Polish, the product's default, for themselves. */
beforeEach(() => {
	if (typeof document !== 'undefined') document.documentElement.lang = 'en';
});

/** Stands in for the browser features SUI dialogs, menus and charts need and jsdom lacks. */
export function stubDialogs() {
	Object.assign(HTMLDialogElement.prototype, {
		showModal(this: HTMLDialogElement) {
			this.open = true;
		},
		close(this: HTMLDialogElement) {
			if (!this.open) return;
			this.open = false;
			this.dispatchEvent(new Event('close'));
		}
	});
	Object.assign(HTMLElement.prototype, { showPopover() {}, hidePopover() {}, scrollIntoView() {} });
	Object.assign(Element.prototype, {
		checkVisibility: () => true,
		getAnimations: () => [],
		animate: () => ({ cancel() {}, finish() {}, onfinish: null, finished: Promise.resolve() })
	});
	window.matchMedia ??= () =>
		({
			matches: true,
			addEventListener() {},
			removeEventListener() {}
		}) as unknown as MediaQueryList;
	globalThis.ResizeObserver ??= class {
		observe() {}
		unobserve() {}
		disconnect() {}
	};
}

/** Stands in for the dialog, popover, size and animation calls jsdom lacks, so dialogs can open. */
export function stubLayers() {
	HTMLDialogElement.prototype.showModal = function () {
		this.open = true;
	};
	HTMLDialogElement.prototype.close = function () {
		this.open = false;
	};
	HTMLElement.prototype.showPopover = () => {};
	HTMLElement.prototype.hidePopover = () => {};
	Element.prototype.checkVisibility = () => true;
	Element.prototype.animate = () =>
		({
			cancel() {},
			set onfinish(done: () => void) {
				queueMicrotask(done);
			}
		}) as unknown as Animation;
	globalThis.ResizeObserver = class {
		observe() {}
		unobserve() {}
		disconnect() {}
	};
}

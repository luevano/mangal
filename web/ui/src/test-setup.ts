// jsdom has no ResizeObserver (usePinned, FoldBar): one that never fires
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

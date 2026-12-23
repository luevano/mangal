import { createPinia, setActivePinia } from 'pinia'
import { Teleport } from 'vue'
import { config } from '@vue/test-utils'
import { i18n } from '@/i18n'

// every mount gets the wording dictionary (strict: a missing key throws)
config.global.plugins.push(i18n)
// dialogs are teleported to the page: in a test they stay where a wrapper finds them (the
// library's own stub remounts what's inside on every render)
type Process = (from: unknown, to: { props: object }, ...rest: unknown[]) => void
const teleport = Teleport as unknown as { process: Process }
const process = teleport.process
teleport.process = (from, to, ...rest) => {
  to.props = { ...to.props, disabled: true }
  process(from, to, ...rest)
}
// a title's words alone: its sites' icons need the providers (SiteText has its own test)
config.global.stubs.SiteText = { props: ['text'], template: '<span>{{ text }}</span>' }

// jsdom has no ResizeObserver (usePinned, FoldBar): one that never fires
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

// a badge or a message naming a provider asks the store for it
setActivePinia(createPinia())

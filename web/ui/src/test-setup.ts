import { config } from '@vue/test-utils'
import { i18n } from '@/i18n'

// every mount gets the wording dictionary (strict: a missing key throws)
config.global.plugins.push(i18n)

// jsdom has no ResizeObserver (usePinned, FoldBar): one that never fires
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

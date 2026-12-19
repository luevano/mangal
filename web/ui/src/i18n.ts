import { createI18n } from 'vue-i18n'
import en from '@i18n/en.json'

// the wording dictionary (mangal's i18n/en.json, shared with the Go side): components use
// useI18n().t, plain functions i18n.global.t. In tests a missing key throws.
export const i18n = createI18n({
  legacy: false,
  locale: 'en',
  fallbackLocale: 'en',
  messages: { en },
  missing:
    import.meta.env.MODE === 'test'
      ? (_locale, key) => {
          throw new Error(`missing message ${key}`)
        }
      : undefined
})

export const t = i18n.global.t

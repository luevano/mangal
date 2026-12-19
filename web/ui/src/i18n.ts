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

// tCode renders a server text sent as a code (a health finding's message or note, a plan's
// summary): its args' n is the count of a plural message (Go's i18n.Text does the same);
// the server's English text when this UI doesn't know the code.
export function tCode(code: string | undefined, args: Record<string, string> | undefined, english: string | undefined): string {
  if (!code || !i18n.global.te(code)) return english ?? ''
  const named = args ?? {}
  return named.n !== undefined ? t(code, named, Number(named.n)) : t(code, named)
}

// refArgs are the args of a server text that name a library manga by its id (core's
// refArgs): shown as the manga's reference when the text's refs have it
export const refArgs = ['manga', 'keep', 'other']

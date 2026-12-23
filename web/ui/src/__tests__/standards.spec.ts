import { expect, it } from 'vitest'

// what every page builds from the shared components (docs/ui-decisions.md, "Components"), not
// by hand: a new exception needs its reason here
const files = import.meta.glob<string>(['../**/*.vue'], {
  query: '?raw',
  import: 'default',
  eager: true
})
const templates = Object.entries(files).map(([path, text]) => ({
  file: path.replace('../', ''),
  html: text.slice(text.indexOf('\n<template>'), text.lastIndexOf('</template>')),
  // the script's functions opening a plan
  openers: [...text.matchAll(/\n(?:async )?function (\w+)\([^]*?\n}/g)]
    .filter((m) => /\b(?:plan|usePlan\(\))\.open\(/.test(m[0]))
    .map((m) => m[1]!)
}))
// every match in the templates, as "file: match", but in the files allowed
const uses = (re: RegExp, allowed: string[] = []) =>
  templates
    .filter((t) => !allowed.some((a) => t.file.endsWith(a)))
    .flatMap((t) => [...t.html.matchAll(re)].map((m) => `${t.file}: ${m[0].replace(/\s+/g, ' ')}`))
const attrs = String.raw`(?:[^<>"]|"[^"]*")*`
const buttons = templates.flatMap((t) =>
  [...t.html.matchAll(new RegExp(`<button\\b(${attrs})>([\\s\\S]*?)</button\\s*>`, 'g'))].map(
    (m) => ({
      file: t.file,
      attrs: m[1]!,
      body: m[2]!.trim(),
      opens: new RegExp(
        `@click="[^"]*(?:[oO]pen = true|plan\\.open\\(${t.openers.map((f) => `|\\b${f}\\b`).join('')})`
      ).test(m[1]!)
    })
  )
)

it('reads the templates', () => {
  expect(templates.length).toBeGreaterThan(100)
  expect(buttons.length).toBeGreaterThan(200)
})

it('a popup is a ModalShell (or FormModal), in one of its sizes', () => {
  expect(
    uses(/class="[^"]*\bmodal(-dialog|-lg|-xl|-sm|-content)?[\s"][^>]*/g, ['ModalShell.vue'])
  ).toEqual([])
  expect(uses(/dialog-class=/g)).toEqual([])
})

it('a choice is a PickBox (or ChoiceBoxes)', () => {
  expect(uses(/type="radio"/g, ['PickBox.vue'])).toEqual([])
})

it("a metadata id is a MetaIDBadge, a site's name has its icon", () => {
  // its name and id side by side, by hand
  expect(uses(/\{\{\s*sourceNames\[[^}]*\}\}/g)).toEqual([])
  expect(uses(/\{\{\s*[\w.]+\.service\s*\}\}/g)).toEqual([])
  expect(uses(/\{\{\s*[\w.]+\.provider\s*\}\}/g)).toEqual([])
})

it('an action in words looks like a button', () => {
  // the more/less of a cut text, a sortable or folding header, a template's fields
  const allowed = [
    'MetadataCard.vue',
    'MangaHeader.vue',
    'SortTh.vue',
    'FolderNamesDialog.vue',
    'PlanRow.vue',
    'RewritePlan.vue',
    'ProvidersView.vue',
    'ConfigView.vue',
    'VersionToggle.vue',
    // compact: its icon alone
    'PauseButton.vue'
  ]
  const words = buttons.filter(
    (b) => b.attrs.includes('btn-link') && b.body.replace(/<i\b[^>]*>(<\/i>)?/g, '').trim()
  )
  expect(
    words.filter((b) => !allowed.some((a) => b.file.endsWith(a))).map((b) => `${b.file}: ${b.body}`)
  ).toEqual([])
})

it('a button opening a popup says so (▸)', () => {
  // a row's trash icon or the corner's ? alone says enough
  const opening = buttons.filter(
    (b) => b.opens && !/^<i class="bi bi-(trash|question-lg)" \/>$/.test(b.body)
  )
  expect(opening.length).toBeGreaterThan(5)
  expect(
    opening.filter((b) => !/\bopens\b/.test(b.attrs)).map((b) => `${b.file}: ${b.body}`)
  ).toEqual([])
})

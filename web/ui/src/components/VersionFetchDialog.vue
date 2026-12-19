<script setup lang="ts">
import HelpText from '@/components/HelpText.vue'
import { computed, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { ChangeResponse, VersionFetchRequest } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import InfoTip from '@/components/InfoTip.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import PreviewDialog from '@/components/PreviewDialog.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import SettingLink from '@/components/SettingLink.vue'
import { mangaProfileName, missingUpscaler, requestOf, resolve, useMemoryEstimate, type ProcessingChoice } from '@/composables/processing'
import { useLoad } from '@/composables/useLoad'
import { pdfHelp, repackFormatLabel, repackFormats } from '@/composables/versions'
import { useProfiles } from '@/stores/profiles'
import { fillSpec } from '@/composables/fill'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

// a library manga and another provider (MANGA-102): pick the provider's manga, then what to
// do with it: versions of the chapters (the given ones, else every one; the chapters in use
// stay), the chapters the source can't get (the provider page's fill), or change the
// manga's source to it (a move: the folder and title follow the settings). Given chapters: versions only. The plan dialog follows.
const props = defineProps<{ open: boolean; manga: number; title: string; provider?: string; sourceMangaId?: string; paths: string[]; chapters?: number }>()
const emit = defineEmits<{ close: [] }>()

const providers = useProviders()
const st = useStatus()
const form = reactive({ from: '', from_manga_id: '', mode: 'versions' as 'versions' | 'fill' | 'source', format: '', preview: true })
// the preview being made or shown (its id)
const previewing = ref<string>()

// the versions' format (download.format by default) and processing (the manga's by default)
const choice = ref<ProcessingChoice>({ pick: 'manga' })
const config = useLoad(() => (props.open ? ok(client.GET('/v1/config')) : Promise.resolve(undefined)), [() => props.open])
const defaultFormat = computed(() => String(config.data.value?.find((e) => e.key === 'download.format')?.value ?? 'CBZ').toUpperCase())
const format = computed(() => form.format || defaultFormat.value)
const info = useLoad(() => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)), [() => props.open])
const versions = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: props.manga } } })) : Promise.resolve(undefined)),
  [() => props.open]
)
const profiles = useProfiles()
const sources = computed(() => ({ manga: versions.data.value?.effective, default: info.data.value?.default, profiles: profiles.list }))
const steps = computed(() => requestOf(choice.value, sources.value))
// the server's estimate from the library's chapters (the other provider's are about the same)
const memory = useMemoryEstimate(
  () => (props.open ? props.manga : undefined),
  () => props.paths,
  () => steps.value
)
// a processed chapter can be previewed before it's kept: one, held in memory
const noPreview = computed(() => {
  if (props.paths.length !== 1) return 'One chapter at a time: get a version of one chapter to preview it.'
  if (memory.value?.stream) return 'Too big to hold in memory: it is written page by page, so there is no preview (download.process.memory_limit).'
  return ''
})// a PDF download has no pages to process; an upscaler not set up: the picker links to it
const blocked = computed(() => mode.value === 'versions' && ((!!steps.value && format.value === 'PDF') || !!missingUpscaler(resolve(choice.value, sources.value), info.data.value?.upscalers)))
watch(
  () => props.open,
  (open) => {
    if (!open) return
    form.format = ''
    form.preview = true
    choice.value = { pick: 'manga' }
  }
)

const modes = computed(() => {
  if (props.paths.length) return []
  const out: { value: typeof form.mode; label: string; help: string }[] = []
  if (props.chapters && st.allows('POST /v1/library/mangas/{id}/versions/fetch'))
    out.push({ value: 'versions', label: 'Get versions of your chapters', help: `Every chapter matched by number, kept next to yours. Yours stay in use.` })
  if (props.provider && props.sourceMangaId && st.allows('POST /v1/providers/{provider}/fill'))
    out.push({ value: 'fill', label: "Get the chapters you don't have", help: `Those ${providers.name(props.provider)} can't download, into this manga's folder.` })
  if (st.allows('POST /v1/library/move')) out.push({ value: 'source', label: 'Change provider', help: 'New chapters and the watch come from it; the folder and title follow the settings (the plan shows how).' })
  return out
})
// opening starts at the first offered; a choice no longer offered falls back to it
watch(
  [() => props.open, modes],
  ([open], [wasOpen]) => {
    if (modes.value.length && ((open && !wasOpen) || !modes.value.some((m) => m.value === form.mode))) form.mode = modes.value[0]!.value
  },
  { immediate: true }
)
const mode = computed(() => (props.paths.length ? 'versions' : form.mode))

function body(): VersionFetchRequest {
  const b: VersionFetchRequest = { from: form.from }
  if (form.from_manga_id) b.from_manga_id = form.from_manga_id
  if (props.paths.length) b.chapters = props.paths
  if (form.format && form.format !== defaultFormat.value) b.format = form.format
  if (steps.value) b.processing = steps.value
  if (steps.value && form.preview && !noPreview.value) b.preview = true
  return b
}

// the fetch's plan as the plan dialog's (no hash: the job checks again when it runs)
async function run(apply: boolean): Promise<ChangeResponse> {
  const r = await ok(client.POST('/v1/library/mangas/{id}/versions/fetch', { params: { path: { id: props.manga }, query: apply ? { apply: true } : {} }, body: body() }))
  const from = `${providers.name(r.from ?? form.from)}${r.from_manga_title ? ` "${r.from_manga_title}"` : ''}`
  return {
    applied: apply,
    plan: { kind: 'version-fetch', hash: '', summary: `${r.found.length} chapters from ${from}, as versions`, lines: r.lines, warnings: r.warnings, blocked: r.blocked, nothing: !r.found.length, detail: r },
    preview: r.preview,
    result: apply ? { kind: 'version-fetch', summary: r.job ? `Queued: ${r.job.title}` : 'Nothing to get.' } : undefined
  }
}

function submit() {
  emit('close')
  const plan = usePlan()
  if (mode.value === 'fill') {
    const b = () => ({ manga_id: props.sourceMangaId!, from: form.from, ...(form.from_manga_id ? { from_manga_id: form.from_manga_id } : {}) })
    plan.open(fillSpec(props.provider!, b, props.title))
  } else if (mode.value === 'source') {
    const b: Record<string, unknown> = { manga: props.manga, provider: form.from }
    if (form.from_manga_id) b.manga_id = form.from_manga_id
    else b.query = props.title
    plan.open({ title: `Change the provider of ${props.title} to ${providers.name(form.from)}`, verb: 'Change provider', run: change('POST', '/library/move', b) })
  } else {
    const preview = !!body().preview
    plan.open({
      title: props.paths.length === 1 ? `Get a version of ${props.title}'s chapter` : `Get versions of ${props.title}'s chapters`,
      verb: preview ? 'Get it and preview' : 'Get them',
      run,
      onApplied: (res) => {
        if (!res.preview) return
        plan.close()
        previewing.value = res.preview
      }
    })
  }
}
</script>

<template>
  <FormModal :title="paths.length ? 'Get versions from another provider' : 'From another provider'" :open="open" submit-text="Plan" :disabled="!form.from || blocked" size="lg" @close="emit('close')" @submit="submit">
    <HelpText v-if="paths.length" class="mt-0 mb-2">{{ paths.length === 1 ? 'This chapter' : `The ${paths.length} selected chapters` }}, matched by number, kept as versions. Yours stay in use.</HelpText>
    <fieldset v-if="modes.length" class="mb-3" data-test="fetch-modes">
      <div v-for="m in modes" :key="m.value" class="form-check">
        <input :id="`fetch-mode-${m.value}`" v-model="form.mode" class="form-check-input" type="radio" :value="m.value" :data-test="`fetch-mode-${m.value}`" />
        <label class="form-check-label" :for="`fetch-mode-${m.value}`">{{ m.label }}</label>
        <HelpText class="mt-0">{{ m.help }}</HelpText>
      </div>
    </fieldset>
    <MultiSearch storage-key="mangal.fill.providers" :query="title" :exclude="provider" :picked="`${form.from}/${form.from_manga_id}`" @pick="(p, m) => Object.assign(form, { from: p, from_manga_id: m.id })" />
    <div class="row g-2 mb-2">
      <div class="col-sm-6">
        <label class="form-label small mb-0">Provider</label>
        <select v-model="form.from" class="form-select form-select-sm" data-test="version-fetch-from">
          <option v-for="p in providers.enabled" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </div>
      <div class="col-sm-6">
        <label class="form-label small mb-0">Manga id</label>
        <input v-model.trim="form.from_manga_id" class="form-control form-control-sm" placeholder="optional: the title is searched" />
      </div>
    </div>
    <section v-if="mode === 'versions'" class="mt-3" data-test="fetch-options">
      <div class="d-flex flex-wrap align-items-center gap-2 small mb-2">
        <label for="vf-format">Format</label>
        <select id="vf-format" :value="format" class="form-select form-select-sm w-auto" data-test="fetch-format" @change="form.format = ($event.target as HTMLSelectElement).value">
          <option v-for="f in repackFormats" :key="f" :value="f">{{ repackFormatLabel(f) }}{{ f === defaultFormat ? ' · default' : '' }}</option>
        </select>
        <SettingLink setting="download.format">Change the default</SettingLink>
      </div>
      <HelpText v-if="format === 'PDF'" class="mt-0 mb-2" data-test="fetch-pdf-help">{{ pdfHelp }}{{ steps ? ' Pick another format to process them.' : '' }}</HelpText>
      <label class="form-label small mb-1" for="vf-pick">Processing</label>
      <ProcessingPicker v-model="choice" :info="info.data.value" :manga="versions.data.value?.effective" :manga-profile="mangaProfileName(versions.data.value)" :memory="memory" id-prefix="vf" />
      <HelpText>Each version is repacked once downloaded; the unprocessed one is kept too when the manga keeps originals.</HelpText>
      <div v-if="steps" class="form-check mt-2 mb-0">
        <input id="vf-preview" v-model="form.preview" class="form-check-input" type="checkbox" :disabled="!!noPreview" data-test="fetch-preview" />
        <label class="form-check-label" for="vf-preview">Preview first</label>
        <InfoTip v-if="noPreview" :text="noPreview" data-test="fetch-no-preview" />
      </div>
    </section>
  </FormModal>
  <PreviewDialog v-if="previewing" :id="previewing" :manga="manga" :title="title" @close="previewing = undefined" />
</template>

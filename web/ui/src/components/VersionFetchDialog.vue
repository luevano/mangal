<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { useI18n } from 'vue-i18n'
import LeftOutNote from '@/components/LeftOutNote.vue'
import HelpText from '@/components/HelpText.vue'
import { computed, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { ChangeResponse, VersionFetchRequest, VolumeChapterRef } from '@/api/schemas'
import ChaptersField from '@/components/ChaptersField.vue'
import { validChapters } from '@/composables/chapterRange'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import FormModal from '@/components/FormModal.vue'
import InfoTip from '@/components/InfoTip.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import PreviewDialog from '@/components/PreviewDialog.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import SettingLink from '@/components/SettingLink.vue'
import {
  mangaProfileName,
  missingUpscaler,
  requestOf,
  resolve,
  useMemoryEstimate,
  type ProcessingChoice
} from '@/composables/processing'
import { useLoad } from '@/composables/useLoad'
import { defaultFormat, pdfHelp, repackFormatLabel, repackFormats } from '@/composables/versions'
import { numberRanges } from '@/composables/leftOut'
import { useProfiles } from '@/stores/profiles'
import { fillSpec, queuedText } from '@/composables/fill'
import { usePlan, type ChapterPick } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a library manga and another provider (MANGA-102): pick the provider's manga, then what to
// do with it: versions of the chapters (the given ones, else every one; the chapters in use
// stay), the chapters the source can't get (the fill), or change the
// manga's source to it (a move: the folder and title follow the settings). Given chapters: versions only. The plan dialog follows.
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  provider?: string
  sourceMangaId?: string
  paths: string[]
  chapters?: number
  // a processed chapter's original again: from here, not processed, nothing to pick
  original?: { provider: string; manga_id: string }
  leftOut?: string
  // only these chapters the library lacks: the fill, of them
  missing?: VolumeChapterRef[]
}>()
const emit = defineEmits<{ close: [] }>()

const providers = useProviders()
const st = useStatus()
const form = reactive({
  from: '',
  from_manga_id: '',
  chapters: '',
  mode: 'versions' as 'versions' | 'fill' | 'source',
  format: '',
  preview: true
})
// the preview being made or shown (its id)
const previewing = ref<string>()

// the versions' format (download.format by default) and processing (the manga's by default)
const choice = ref<ProcessingChoice>({ pick: 'manga' })
const config = useLoad(
  () => (props.open ? ok(client.GET('/v1/config')) : Promise.resolve(undefined)),
  [() => props.open]
)
const defaultFmt = computed(() => defaultFormat(config.data.value))
const format = computed(() => form.format || defaultFmt.value)
const info = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)),
  [() => props.open]
)
const versions = useLoad(
  () =>
    props.open
      ? ok(
          client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: props.manga } } })
        )
      : Promise.resolve(undefined),
  [() => props.open]
)
const profiles = useProfiles()
const sources = computed(() => ({
  manga: versions.data.value?.effective,
  default: info.data.value?.default,
  profiles: profiles.list
}))
const steps = computed(() => requestOf(choice.value, sources.value))
// the server's estimate from the library's chapters (the other provider's are about the same)
const memory = useMemoryEstimate(
  () => (props.open ? props.manga : undefined),
  () => props.paths,
  () => steps.value
)
// a processed chapter can be previewed before it's kept: one, held in memory
const noPreview = computed(() => {
  if (props.paths.length !== 1) return t('version_fetch.no_preview_one')
  if (memory.value?.stream)
    return t('version_fetch.no_preview_too_big', { key: 'download.process.memory_limit' })
  return ''
})
// a PDF download has no pages to process; an upscaler not set up: the picker links to it
const blocked = computed(
  () =>
    mode.value === 'versions' &&
    ((!!steps.value && format.value === 'PDF') ||
      !!missingUpscaler(resolve(choice.value, sources.value), info.data.value?.upscalers))
)
// the plan asks with the form after the dialog closed: it's only reset when it opens
watch(
  () => props.open,
  (open) => {
    if (!open) return
    form.from = form.from_manga_id = form.chapters = ''
    form.format = ''
    form.preview = true
    choice.value = props.original ? { pick: 'custom', custom: {} } : { pick: 'manga' }
    if (props.original)
      Object.assign(form, { from: props.original.provider, from_manga_id: props.original.manga_id })
  }
)

const modes = computed(() => {
  if (props.paths.length || props.missing) return []
  const out: { value: typeof form.mode; label: string; help: string }[] = []
  if (props.chapters && st.allows('POST /v1/library/mangas/{id}/versions/fetch'))
    out.push({
      value: 'versions',
      label: t('version_fetch.mode.versions'),
      help: t('version_fetch.mode.versions_help')
    })
  if (props.provider && props.sourceMangaId && st.allows('POST /v1/providers/{provider}/fill'))
    out.push({
      value: 'fill',
      label: t('version_fetch.mode.fill'),
      help: t('version_fetch.mode.fill_help', { provider: providers.name(props.provider) })
    })
  if (st.allows('POST /v1/library/move'))
    out.push({
      value: 'source',
      label: t('plan.verb.change_provider'),
      help: t('version_fetch.mode.source_help')
    })
  return out
})
// opening starts at the first offered; a choice no longer offered falls back to it
watch(
  [() => props.open, modes],
  ([open], [wasOpen]) => {
    if (
      modes.value.length &&
      ((open && !wasOpen) || !modes.value.some((m) => m.value === form.mode))
    )
      form.mode = modes.value[0]!.value
  },
  { immediate: true }
)
const mode = computed(() => (props.missing ? 'fill' : props.paths.length ? 'versions' : form.mode))

function body(): VersionFetchRequest {
  const b: VersionFetchRequest = { from: form.from, from_manga_id: form.from_manga_id }
  if (props.paths.length) b.chapters = props.paths
  if (form.format && form.format !== defaultFmt.value) b.format = form.format
  if (steps.value) b.processing = steps.value
  if (steps.value && form.preview && !noPreview.value) b.preview = true
  return b
}

// the fetch's plan as the plan dialog's (no hash: the job checks again when it runs)
async function run(apply: boolean, pick: ChapterPick, fresh?: string[]): Promise<ChangeResponse> {
  const r = await ok(
    client.POST('/v1/library/mangas/{id}/versions/fetch', {
      params: { path: { id: props.manga }, query: apply ? { apply: true } : {} },
      body: {
        ...body(),
        fresh,
        ...(apply && pick.positions ? { chapters: pick.positions } : {})
      }
    })
  )
  return {
    applied: apply,
    plan: {
      kind: 'version-fetch',
      hash: '',
      lines: r.lines,
      line_codes: r.line_codes,
      warnings: r.warnings,
      warning_codes: r.warning_codes,
      blocked: r.blocked,
      blocked_codes: r.blocked_codes,
      nothing: !r.found.length,
      detail: r
    },
    preview: r.preview,
    result: apply ? { kind: 'version-fetch', summary: queuedText(r.job?.title) } : undefined
  }
}

function submit() {
  const close = () => emit('close')
  const plan = usePlan()
  if (mode.value === 'fill') {
    const b = () => ({
      manga_id: props.sourceMangaId!,
      from: form.from,
      from_manga_id: form.from_manga_id,
      ...(form.chapters ? { chapters: form.chapters } : {}),
      ...(props.missing ? { missing: props.missing } : {})
    })
    plan.open({ ...fillSpec(props.provider!, b, props.title), close })
  } else if (mode.value === 'source') {
    const b: Record<string, unknown> = {
      manga: props.manga,
      provider: form.from,
      manga_id: form.from_manga_id
    }
    plan.open({
      close,
      title: t('version_fetch.change_provider_title', {
        title: props.title,
        provider: providers.name(form.from)
      }),
      verb: t('plan.verb.change_provider'),
      run: change('POST', '/library/move', b)
    })
  } else {
    const preview = !!body().preview
    const pick: ChapterPick = {}
    plan.open({
      close,
      title: t('version_fetch.title', { title: props.title }, props.paths.length),
      verb: preview ? t('plan.verb.get_it_and_preview') : t('plan.verb.get_them'),
      run: (apply) => run(apply, pick),
      pick,
      again: (id) => run(false, pick, [id]),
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
  <FormModal
    :title="
      original
        ? t('version_fetch.title_original')
        : paths.length
          ? t('version_fetch.title_versions')
          : missing
            ? t(
                'version_fetch.title_missing',
                { chapters: numberRanges(missing.map((c) => c.number)) },
                missing.length
              )
            : t('version_fetch.title_from')
    "
    :open="open"
    :submit-text="t('fill.plan')"
    :disabled="
      !form.from_manga_id ||
      blocked ||
      (mode === 'fill' && !!form.chapters && !validChapters(form.chapters))
    "
    size="medium"
    tall
    @close="emit('close')"
    @submit="submit"
  >
    <HelpText v-if="paths.length" class="mt-0 mb-2">{{
      original
        ? t('version_fetch.original_help', { provider: providers.name(original.provider) })
        : t('version_fetch.selected_help', paths.length)
    }}</HelpText>
    <LeftOutNote :text="leftOut" />
    <ChoiceBoxes
      v-if="modes.length"
      v-model="form.mode"
      class="mb-3"
      :choices="modes"
      test="fetch-mode"
      columns
      data-test="fetch-modes"
    />
    <MultiSearch
      v-if="!original"
      :query="title"
      :exclude="provider"
      :picked="`${form.from}/${form.from_manga_id}`"
      @search="form.from = form.from_manga_id = ''"
      @pick="(p, m) => Object.assign(form, { from: p, from_manga_id: m.id })"
    />
    <UnfoldBox :open="mode === 'fill'">
      <template v-if="!missing">
        <label class="form-label small mb-0" for="vf-chapters">{{ t('fill.chapters') }}</label>
        <ChaptersField
          id="vf-chapters"
          v-model="form.chapters"
          :placeholder="t('fill.chapters_placeholder')"
          data-test="fetch-chapters"
        />
      </template>
      <div class="d-flex flex-wrap align-items-center gap-2 small mt-3" data-test="fill-as">
        <span>{{ t('version_fetch.fill_as') }}</span>
        <DownloadProcessingBadge :library="manga" :title="title" />
        <SettingLink setting="download.format">{{ t('version_fetch.change_format') }}</SettingLink>
      </div>
      <HelpText>{{ t('version_fetch.fill_as_help') }}</HelpText>
    </UnfoldBox>
    <UnfoldBox :open="mode === 'versions'"
      ><section class="mt-3" data-test="fetch-options">
        <div class="d-flex flex-wrap align-items-center gap-2 small mb-2">
          <label for="vf-format">{{ t('version_fetch.format') }}</label>
          <select
            id="vf-format"
            :value="format"
            class="form-select form-select-sm w-auto"
            data-test="fetch-format"
            @change="form.format = ($event.target as HTMLSelectElement).value"
          >
            <option v-for="f in repackFormats" :key="f" :value="f">
              {{
                f === defaultFmt
                  ? t('version_fetch.format_default', { format: repackFormatLabel(f) })
                  : repackFormatLabel(f)
              }}
            </option>
          </select>
          <SettingLink setting="download.format">{{
            t('version_fetch.change_default')
          }}</SettingLink>
        </div>
        <UnfoldBox :open="format === 'PDF'"
          ><HelpText class="mt-0 mb-2" data-test="fetch-pdf-help">{{
            steps ? t('version_fetch.pdf_help_steps', { help: pdfHelp }) : pdfHelp
          }}</HelpText></UnfoldBox
        >
        <template v-if="!original">
          <label class="form-label small mb-1" for="vf-pick">{{
            t('version_fetch.processing')
          }}</label>
          <ProcessingPicker
            v-model="choice"
            :info="info.data.value"
            :manga="versions.data.value?.effective"
            :manga-profile="mangaProfileName(versions.data.value)"
            :memory="memory"
            id-prefix="vf"
          />
          <HelpText>{{ t('version_fetch.processing_help') }}</HelpText>
          <UnfoldBox :open="!!steps"
            ><div class="form-check mt-2 mb-0">
              <input
                id="vf-preview"
                v-model="form.preview"
                class="form-check-input"
                type="checkbox"
                :disabled="!!noPreview"
                data-test="fetch-preview"
              />
              <label class="form-check-label" for="vf-preview">{{
                t('version_fetch.preview_first')
              }}</label>
              <InfoTip v-if="noPreview" :text="noPreview" data-test="fetch-no-preview" /></div
          ></UnfoldBox>
        </template></section
    ></UnfoldBox>
  </FormModal>
  <PreviewDialog
    v-if="previewing"
    :id="previewing"
    :manga="manga"
    :title="title"
    @close="previewing = undefined"
  />
</template>

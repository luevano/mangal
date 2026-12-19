<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import CodeText from '@/components/CodeText.vue'
import ExternalLink from '@/components/ExternalLink.vue'
import { computed, reactive, ref, watch } from 'vue'
import { change } from '@/api/changes'
import { errorMessage } from '@/api/errors'
import type { AddBinding, AddLibraryRequest, MetadataResult, Plan } from '@/api/schemas'
import client, { ok } from '@/api/client'
import { useLoad } from '@/composables/useLoad'
import BindMenu from '@/components/BindMenu.vue'
import FileChip from '@/components/FileChip.vue'
import HelpText from '@/components/HelpText.vue'
import ProviderName from '@/components/ProviderName.vue'
import MatchPill from '@/components/MatchPill.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import ModalShell from '@/components/ModalShell.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import { storedOf, type ProcessingChoice } from '@/composables/processing'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'
import { useMetadataSources } from '@/composables/metadataSources'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

// Add to library (MANGA-123): a provider's manga into the library before any download, its
// folder planned from the bindings. The bindings start as what a download would bind (the
// server's plan); changing one plans again (the folder name is live). Add hands the whole
// request to the plan dialog, as every change.
const props = defineProps<{ open: boolean; provider: string; mangaId: string; title: string }>()
const emit = defineEmits<{ close: [] }>()

// the plan's detail (core.AddDetail, Go's field names)
interface AddDetail {
  Folder: string
  Bindings:
    | {
        source: string
        id: string
        origin?: string
        score?: number
        approved?: boolean
        default?: boolean
      }[]
    | null
  Watched?: boolean
  Exists?: boolean
  // the library manga that has it from another provider, can take it as a source
  Other?: { ID: number; Title: string; Provider: string; Folder: string } | null
}

const plan = usePlan()
const sources = useMetadataSources()
const cutoff = computed(() => sources.value[0]?.match_score ?? 0.85)

const bindings = ref<AddBinding[]>()
const form = reactive({
  watch: '' as '' | 'paused' | 'started',
  from: undefined as number | undefined,
  schedule: '',
  download: '' as '' | 'all' | 'from',
  downloadFrom: undefined as number | undefined
})
// its processing of new chapter downloads (MANGA-52): the server's default unless picked
const processing = ref<ProcessingChoice>({ pick: 'default' })
const processingInfo = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)),
  [() => props.open]
)
// its own folder (undefined) or another source of the library's manga (MANGA-123)
const asSourceOf = ref<number>()
const other = ref<NonNullable<AddDetail['Other']>>()
const planned = ref<Plan>()
const detail = computed(() => planned.value?.detail as AddDetail | undefined)
const default_ = computed(() => detail.value?.Bindings?.find((b) => b.default)?.source)
const planning = ref(false)
const error = ref('')

function body(): AddLibraryRequest {
  const b: AddLibraryRequest = { provider: props.provider, manga_id: props.mangaId }
  if (bindings.value) b.bindings = bindings.value
  const stored = storedOf(processing.value)
  if (stored) b.processing = stored
  if (asSourceOf.value) b.as_source_of = asSourceOf.value
  if (form.watch) {
    b.watch = form.watch
    if (form.from !== undefined && String(form.from) !== '') b.watch_from = Number(form.from)
    if (form.schedule.trim()) b.watch_schedule = form.schedule.trim()
  }
  if (form.download === 'all') b.download = 'all'
  if (
    form.download === 'from' &&
    form.downloadFrom !== undefined &&
    String(form.downloadFrom) !== ''
  )
    b.download = `${form.downloadFrom}-`
  return b
}

// each plan's answer after a newer one is nobody's
let round = 0
async function replan() {
  const mine = ++round
  planning.value = true
  error.value = ''
  try {
    const res = await change('POST', '/library', body())(false, {})
    if (mine !== round) return
    planned.value = res.plan
    const d = res.plan?.detail as AddDetail | undefined
    // the chosen one stays offered while it's picked
    if (d?.Other || !asSourceOf.value) other.value = d?.Other ?? undefined
    bindings.value ??= (d?.Bindings ?? []).map((b) => ({
      source: b.source,
      id: b.id,
      origin: b.origin,
      score: b.score,
      approved: b.approved
    }))
  } catch (e) {
    if (mine === round) error.value = errorMessage(e)
  }
  if (mine === round) planning.value = false
}

watch(
  () => props.open,
  (open) => {
    if (!open) return
    bindings.value = undefined
    processing.value = { pick: 'default' }
    asSourceOf.value = undefined
    other.value = undefined
    planned.value = undefined
    Object.assign(form, {
      watch: '',
      from: undefined,
      schedule: '',
      download: '',
      downloadFrom: undefined
    })
    replan()
  },
  { immediate: true }
)

watch(asSourceOf, () => {
  if (props.open) replan()
})

// the picker: another id of a site (a row's Change, or Bind another site)
const pickerOpen = ref(false)
const pickerSource = ref<string>()
function pick(source?: string) {
  pickerSource.value = source
  pickerOpen.value = true
}
function picked(r: MetadataResult) {
  pickerOpen.value = false
  const rest = (bindings.value ?? []).filter((b) => b.source !== r.source)
  bindings.value = [...rest, { source: r.source, id: r.id, origin: 'picked' }]
  replan()
}
function remove(b: AddBinding) {
  bindings.value = (bindings.value ?? []).filter((x) => x !== b)
  replan()
}

const blocked = computed(() => (planned.value?.blocked?.length ?? 0) > 0)
function add() {
  const req = body()
  emit('close')
  plan.open({
    title: t('provider_manga.add_dialog.title', { title: props.title }),
    verb: t('plan.verb.add'),
    run: change('POST', '/library', req)
  })
}
</script>

<template>
  <ModalShell
    :title="t('provider_manga.add_dialog.title', { title })"
    :open="open && !pickerOpen"
    size="lg"
    form
    data-test="add-dialog"
    @close="emit('close')"
    @submit="add"
  >
    <div v-if="error" class="alert alert-danger py-2" data-test="add-error">{{ error }}</div>
    <div v-if="!planned && planning" class="text-secondary">
      <span class="spinner-border spinner-border-sm me-2" />{{
        t('provider_manga.add_dialog.finding')
      }}
    </div>
    <template v-if="planned">
      <section class="add-section" data-test="add-section">
        <h6 class="add-head">
          <i class="bi bi-folder2" /> {{ t('provider_manga.add_dialog.folder') }}
        </h6>
        <template v-if="other">
          <div class="form-check">
            <input
              id="add-own-folder"
              v-model="asSourceOf"
              class="form-check-input"
              type="radio"
              :value="undefined"
              data-test="add-own-folder"
            />
            <label class="form-check-label" for="add-own-folder">{{
              t('provider_manga.add_dialog.own_folder')
            }}</label>
          </div>
          <div class="form-check mb-1">
            <input
              id="add-as-source"
              v-model="asSourceOf"
              class="form-check-input"
              type="radio"
              :value="other.ID"
              data-test="add-as-source"
            />
            <label class="form-check-label" for="add-as-source">
              <i18n-t
                :keypath="
                  other.Provider
                    ? 'provider_manga.add_dialog.as_source_from'
                    : 'provider_manga.add_dialog.as_source'
                "
                scope="global"
                ><template #title>{{ other.Title }}</template
                ><template #provider
                  ><ProviderName v-if="other.Provider" :id="other.Provider" /></template
              ></i18n-t>
            </label>
          </div>
        </template>
        <div>
          <FileChip :path="detail?.Folder ?? ''" data-test="add-folder" /><span
            v-if="planning"
            class="spinner-border spinner-border-sm ms-2"
          />
        </div>
        <HelpText v-if="asSourceOf">{{
          t('provider_manga.add_dialog.shared', { title: other?.Title })
        }}</HelpText>
        <HelpText v-else>{{ t('provider_manga.add_dialog.folder_help') }}</HelpText>
      </section>

      <section class="add-section">
        <div class="d-flex align-items-center gap-2 mb-1">
          <h6 class="add-head mb-0 me-auto">
            <i class="bi bi-link-45deg" /> {{ t('provider_manga.add_dialog.bindings') }}
          </h6>
          <BindMenu @pick="pick" />
        </div>
        <HelpText v-if="!bindings?.length" class="mt-0" data-test="add-no-bindings">{{
          t('provider_manga.add_dialog.no_bindings')
        }}</HelpText>
        <ul v-else class="list-unstyled mb-0" data-test="add-bindings">
          <li
            v-for="b in bindings"
            :key="b.source"
            class="d-flex flex-wrap align-items-center gap-2 py-1"
          >
            <SiteIcon :source="b.source" />
            <ExternalLink class="py-0" :href="sourceURL(b.source, b.id)"
              >{{ sourceNames[b.source] ?? b.source }} {{ b.id }}</ExternalLink
            >
            <i
              v-if="default_ === b.source && bindings.length > 1"
              class="bi bi-star-fill small"
              :title="t('provider_manga.add_dialog.primary_tip')"
            />
            <span class="small text-secondary">{{
              t(`metadata.origin.${b.origin ?? 'picked'}`)
            }}</span>
            <template v-if="b.origin === 'automatic'">
              <MatchPill :score="b.score ?? 0" :cutoff="cutoff" words />
              <span class="form-check form-check-inline small mb-0">
                <input
                  :id="`add-approve-${b.source}`"
                  v-model="b.approved"
                  class="form-check-input"
                  type="checkbox"
                  data-test="add-approve"
                />
                <label class="form-check-label" :for="`add-approve-${b.source}`">{{
                  t('provider_manga.add_dialog.its_right')
                }}</label>
              </span>
            </template>
            <span class="ms-auto">
              <button
                type="button"
                class="btn btn-sm btn-link py-0"
                data-test="add-change"
                @click="pick(b.source)"
              >
                {{ t('provider_manga.add_dialog.change') }}
              </button>
              <button
                type="button"
                class="btn btn-sm btn-link text-danger py-0"
                :title="t('provider_manga.add_dialog.remove_tip')"
                @click="remove(b)"
              >
                <i class="bi bi-x-lg" />
              </button>
            </span>
          </li>
        </ul>
      </section>

      <section class="add-section">
        <h6 class="add-head"><i class="bi bi-eye" /> {{ t('provider_manga.add_dialog.watch') }}</h6>
        <span v-if="detail?.Watched" class="badge text-bg-light border">{{
          t('provider_manga.add_dialog.watched')
        }}</span>
        <template v-else>
          <div
            v-for="(label, w) in {
              '': t('provider_manga.add_dialog.watch_none'),
              paused: t('provider_manga.add_dialog.watch_paused'),
              started: t('provider_manga.add_dialog.watch_started')
            }"
            :key="w"
            class="form-check form-check-inline"
          >
            <input
              :id="`add-watch-${w || 'off'}`"
              v-model="form.watch"
              class="form-check-input"
              type="radio"
              :value="w"
              data-test="add-watch"
            />
            <label class="form-check-label" :for="`add-watch-${w || 'off'}`">{{ label }}</label>
          </div>
          <div v-if="form.watch" class="row g-2 mt-1">
            <div class="col-sm-4">
              <input
                v-model.number="form.from"
                type="number"
                step="any"
                class="form-control form-control-sm"
                :placeholder="t('provider_manga.add_dialog.from_placeholder')"
                :title="t('provider_manga.add_dialog.from_tip')"
              />
            </div>
            <div class="col-sm-8">
              <input
                v-model="form.schedule"
                class="form-control form-control-sm"
                :placeholder="t('provider_manga.add_dialog.schedule_placeholder')"
                :title="t('provider_manga.add_dialog.schedule_tip')"
              />
            </div>
          </div>
        </template>
      </section>

      <section class="add-section">
        <h6 class="add-head">
          <i class="bi bi-download" /> {{ t('provider_manga.add_dialog.download') }}
        </h6>
        <div
          v-for="(label, d) in {
            '': t('provider_manga.add_dialog.download_none'),
            all: t('provider_manga.add_dialog.download_all'),
            from: t('provider_manga.add_dialog.download_from')
          }"
          :key="d"
          class="form-check form-check-inline"
        >
          <input
            :id="`add-download-${d || 'none'}`"
            v-model="form.download"
            class="form-check-input"
            type="radio"
            :value="d"
            data-test="add-download"
          />
          <label class="form-check-label" :for="`add-download-${d || 'none'}`">{{ label }}</label>
        </div>
        <input
          v-if="form.download === 'from'"
          v-model.number="form.downloadFrom"
          type="number"
          step="any"
          class="form-control form-control-sm d-inline-block w-auto"
          :placeholder="t('provider_manga.add_dialog.chapter_placeholder')"
        />
      </section>

      <section class="add-section">
        <h6 class="add-head">
          <i class="bi bi-gear-wide-connected" /> {{ t('provider_manga.add_dialog.processing') }}
        </h6>
        <ProcessingPicker
          v-model="processing"
          :info="processingInfo.data.value"
          :choices="['none', 'default', 'profile', 'custom']"
          id-prefix="add-proc"
        />
        <HelpText>{{ t('provider_manga.add_dialog.processing_help') }}</HelpText>
      </section>

      <div
        v-for="(w, i) in planned.warnings ?? []"
        :key="'w' + i"
        class="alert alert-warning py-1 my-1 small"
      >
        <CodeText
          :code="planned.warning_codes?.[i]?.code"
          :args="planned.warning_codes?.[i]?.args"
          :english="w"
          :refs="planned.refs"
        />
      </div>
      <div
        v-for="(b, i) in planned.blocked ?? []"
        :key="'b' + i"
        class="alert alert-danger py-1 my-1 small"
        data-test="add-blocked"
      >
        <CodeText
          :code="planned.blocked_codes?.[i]?.code"
          :args="planned.blocked_codes?.[i]?.args"
          :english="b"
          :refs="planned.refs"
        />
      </div>
    </template>

    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ t('provider_manga.add_dialog.cancel') }}
      </button>
      <button
        type="submit"
        class="btn btn-primary"
        :disabled="
          !planned ||
          planning ||
          blocked ||
          (form.download === 'from' && form.downloadFrom === undefined)
        "
        data-test="add-submit"
      >
        {{ t('provider_manga.add_dialog.add') }}
      </button>
    </template>
  </ModalShell>

  <MetadataPicker
    :open="pickerOpen"
    :title="t('provider_manga.add_dialog.bind_title', { title })"
    :query="title"
    :sources="pickerSource ? [pickerSource] : undefined"
    :bound="bindings"
    @close="pickerOpen = false"
    @pick="picked"
  />
</template>

<style scoped>
.add-section {
  border: 1px solid var(--bs-border-color);
  border-radius: var(--bs-border-radius);
  padding: 0.5rem 0.75rem;
  margin-bottom: 0.75rem;
}
.add-head {
  font-size: 0.875rem;
  font-weight: 600;
  margin-bottom: 0.5rem;
}
</style>

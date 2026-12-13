<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { change } from '@/api/changes'
import { errorMessage } from '@/api/errors'
import type { AddBinding, AddLibraryRequest, MetadataResult, Plan, Processing } from '@/api/schemas'
import client, { ok } from '@/api/client'
import { useLoad } from '@/composables/useLoad'
import BindMenu from '@/components/BindMenu.vue'
import MatchPill from '@/components/MatchPill.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import ModalShell from '@/components/ModalShell.vue'
import ProcessingFields from '@/components/ProcessingFields.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'
import { useMetadataSources } from '@/composables/metadataSources'
import { usePlan } from '@/stores/plan'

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
const processing = ref<Processing | null>(null)
const processingInfo = useLoad(() => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)), [() => props.open])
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
  if (processing.value) b.processing = processing.value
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
    processing.value = null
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
    title: `Add ${props.title} to the library`,
    verb: 'Add',
    run: change('POST', '/library', req)
  })
}
</script>

<template>
  <ModalShell
    :title="`Add ${title} to the library`"
    :open="open && !pickerOpen"
    size="lg"
    form
    data-test="add-dialog"
    @close="emit('close')"
    @submit="add"
  >
    <div v-if="error" class="alert alert-danger py-2" data-test="add-error">{{ error }}</div>
    <div v-if="!planned && planning" class="text-secondary">
      <span class="spinner-border spinner-border-sm me-2" />Finding its metadata…
    </div>
    <template v-if="planned">
      <div class="mb-3">
        <div class="form-label mb-1">Folder</div>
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
            <label class="form-check-label" for="add-own-folder">Its own folder</label>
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
              Another source of {{ other.Title
              }}<template v-if="other.Provider"> (from {{ other.Provider }})</template>: its
              downloads go to <span class="mono">{{ other.Folder }}</span>
            </label>
          </div>
        </template>
        <div class="mono" data-test="add-folder">
          {{ detail?.Folder }}<span v-if="planning" class="spinner-border spinner-border-sm ms-2" />
        </div>
        <div v-if="asSourceOf" class="form-text">
          {{ other?.Title }}'s folder: this provider's downloads go there, next to its other
          sources'.
        </div>
        <div v-else class="form-text">
          Named by the folder name template from the primary binding; made by the first download,
          until then it follows the bindings.
        </div>
      </div>

      <div class="mb-3">
        <div class="d-flex align-items-center gap-2 mb-1">
          <span class="form-label mb-0 me-auto">Bindings</span>
          <BindMenu @pick="pick" />
        </div>
        <p v-if="!bindings?.length" class="small text-secondary mb-0" data-test="add-no-bindings">
          None: its name and metadata come from the provider.
        </p>
        <ul v-else class="list-unstyled mb-0" data-test="add-bindings">
          <li
            v-for="b in bindings"
            :key="b.source"
            class="d-flex flex-wrap align-items-center gap-2 py-1"
          >
            <SiteIcon :source="b.source" />
            <a :href="sourceURL(b.source, b.id)" target="_blank" rel="noopener noreferrer"
              >{{ sourceNames[b.source] ?? b.source }} {{ b.id }}</a
            >
            <i
              v-if="default_ === b.source && bindings.length > 1"
              class="bi bi-star-fill small"
              title="The primary: the folder name and the downloads' metadata come from it"
            />
            <span class="small text-secondary">{{ b.origin ?? 'picked' }}</span>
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
                <label class="form-check-label" :for="`add-approve-${b.source}`">it's right</label>
              </span>
            </template>
            <span class="ms-auto">
              <button
                type="button"
                class="btn btn-sm btn-link py-0"
                data-test="add-change"
                @click="pick(b.source)"
              >
                Change
              </button>
              <button
                type="button"
                class="btn btn-sm btn-link text-danger py-0"
                title="No binding of this site"
                @click="remove(b)"
              >
                <i class="bi bi-x-lg" />
              </button>
            </span>
          </li>
        </ul>
      </div>

      <div class="mb-3">
        <div class="form-label mb-1">Watch</div>
        <div v-if="detail?.Watched" class="small text-secondary">Already watched.</div>
        <template v-else>
          <div
            v-for="(label, w) in {
              '': 'No watch',
              paused: 'Add it paused',
              started: 'Add it and start'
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
                placeholder="done up to chapter"
                title="The watch treats the chapters up to it as done"
              />
            </div>
            <div class="col-sm-8">
              <input
                v-model="form.schedule"
                class="form-control form-control-sm"
                placeholder="schedule (watch.schedule)"
                title="A cron schedule, e.g. 0 */8 * * *; empty: the watch.schedule setting"
              />
            </div>
          </div>
        </template>
      </div>

      <div class="mb-2">
        <div class="form-label mb-1">Download now</div>
        <div
          v-for="(label, d) in { '': 'Nothing', all: 'All chapters', from: 'From chapter' }"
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
          placeholder="chapter"
        />
      </div>

      <div class="mb-2">
        <div class="form-label mb-1">Processing of new chapters</div>
        <ProcessingFields v-model="processing" :info="processingInfo.data.value" id-prefix="add-proc" />
      </div>

      <div
        v-for="(w, i) in planned.warnings ?? []"
        :key="'w' + i"
        class="alert alert-warning py-1 my-1 small"
      >
        {{ w }}
      </div>
      <div
        v-for="(b, i) in planned.blocked ?? []"
        :key="'b' + i"
        class="alert alert-danger py-1 my-1 small"
        data-test="add-blocked"
      >
        {{ b }}
      </div>
    </template>

    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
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
        Add
      </button>
    </template>
  </ModalShell>

  <MetadataPicker
    :open="pickerOpen"
    :title="`Bind ${title}`"
    :query="title"
    :sources="pickerSource ? [pickerSource] : undefined"
    :bound="bindings"
    @close="pickerOpen = false"
    @pick="picked"
  />
</template>

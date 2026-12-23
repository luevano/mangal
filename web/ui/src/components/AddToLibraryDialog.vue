<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import CodeText from '@/components/CodeText.vue'
import { computed, reactive, ref, watch } from 'vue'
import { change } from '@/api/changes'
import { errorMessage } from '@/api/errors'
import type { AddBinding, AddLibraryRequest, MetadataResult, Plan } from '@/api/schemas'
import client, { ok } from '@/api/client'
import { useLoad } from '@/composables/useLoad'
import FileChip from '@/components/FileChip.vue'
import ChaptersField from '@/components/ChaptersField.vue'
import { validChapters } from '@/composables/chapterRange'
import MetaIDs, { type MetaID } from '@/components/MetaIDs.vue'
import HelpText from '@/components/HelpText.vue'
import PickBox from '@/components/PickBox.vue'
import ProviderName from '@/components/ProviderName.vue'
import ModalShell from '@/components/ModalShell.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import { storedOf, type ProcessingChoice } from '@/composables/processing'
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

const bindings = ref<AddBinding[]>()
const form = reactive({
  watch: '' as '' | 'paused' | 'started',
  from: undefined as number | undefined,
  schedule: '',
  download: '' as '' | 'all' | 'some',
  chapters: ''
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
  if (form.download === 'some' && validChapters(form.chapters)) b.download = form.chapters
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
      chapters: ''
    })
    replan()
  },
  { immediate: true }
)

watch(asSourceOf, () => {
  if (props.open) replan()
})

// the bindings as the manga page's badges; a change plans again (the folder follows)
const ids = computed<MetaID[]>(() =>
  (bindings.value ?? []).map((b) => ({ ...b, default: b.source === default_.value }))
)
function set(change: (b: AddBinding[]) => AddBinding[]) {
  bindings.value = change(bindings.value ?? [])
  void replan()
}
const onlyPrimary = (list: AddBinding[], source: string) =>
  list.map((b) => ({ ...b, primary: b.source === source || undefined }))
function picked(r: MetadataResult, primary: boolean) {
  set((list) => {
    const next = [
      ...list.filter((b) => b.source !== r.source),
      { source: r.source, id: r.id, origin: 'picked' }
    ]
    return primary ? onlyPrimary(next, r.source) : next
  })
}

const blocked = computed(() => (planned.value?.blocked?.length ?? 0) > 0)
function add() {
  const req = body()
  plan.open({
    close: () => emit('close'),
    title: t('provider_manga.add_dialog.title', { title: props.title }),
    verb: t('plan.verb.add'),
    run: change('POST', '/library', req)
  })
}
</script>

<template>
  <ModalShell
    :title="t('provider_manga.add_dialog.title', { title })"
    :open="open"
    size="medium"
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
          <div class="d-flex flex-wrap gap-1 mb-2" role="radiogroup">
            <PickBox
              id="add-own-folder"
              group="add-folder"
              :checked="asSourceOf === undefined"
              data-test="add-own-folder"
              @pick="asSourceOf = undefined"
              >{{ t('provider_manga.add_dialog.own_folder') }}</PickBox
            >
            <PickBox
              id="add-as-source"
              group="add-folder"
              :checked="asSourceOf === other.ID"
              data-test="add-as-source"
              @pick="asSourceOf = other.ID"
            >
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
            </PickBox>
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
        <h6 class="add-head">
          <i class="bi bi-link-45deg" /> {{ t('provider_manga.add_dialog.bindings') }}
        </h6>
        <MetaIDs
          :ids="ids"
          :title="title"
          unbound
          local
          data-test="add-bindings"
          @set="picked"
          @unset="(source) => set((list) => list.filter((b) => b.source !== source))"
          @approve="
            (source) =>
              set((list) => list.map((b) => (b.source === source ? { ...b, approved: true } : b)))
          "
          @primary="(source) => set((list) => onlyPrimary(list, source))"
        />
        <HelpText v-if="!bindings?.length" data-test="add-no-bindings">{{
          t('provider_manga.add_dialog.no_bindings')
        }}</HelpText>
      </section>

      <section class="add-section">
        <h6 class="add-head"><i class="bi bi-eye" /> {{ t('provider_manga.add_dialog.watch') }}</h6>
        <span v-if="detail?.Watched" class="badge text-bg-light border">{{
          t('provider_manga.add_dialog.watched')
        }}</span>
        <template v-else>
          <div class="d-inline-flex flex-wrap gap-1 me-2" role="radiogroup">
            <PickBox
              v-for="(label, w) in {
                '': t('provider_manga.add_dialog.watch_none'),
                paused: t('provider_manga.add_dialog.watch_paused'),
                started: t('provider_manga.add_dialog.watch_started')
              }"
              :id="`add-watch-${w || 'off'}`"
              :key="w"
              group="add-watch"
              :checked="form.watch === w"
              data-test="add-watch"
              @pick="form.watch = w"
              >{{ label }}</PickBox
            >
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
        <div class="d-inline-flex flex-wrap gap-1 me-2" role="radiogroup">
          <PickBox
            v-for="(label, d) in {
              '': t('provider_manga.add_dialog.download_none'),
              all: t('provider_manga.add_dialog.download_all'),
              some: t('provider_manga.add_dialog.download_some')
            }"
            :id="`add-download-${d || 'none'}`"
            :key="d"
            group="add-download"
            :checked="form.download === d"
            data-test="add-download"
            @pick="form.download = d"
            >{{ label }}</PickBox
          >
        </div>
        <ChaptersField
          v-if="form.download === 'some'"
          v-model="form.chapters"
          data-test="add-chapters"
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

    <template #footer="{ cancel }">
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ cancel }}
      </button>
      <button
        type="submit"
        class="btn btn-primary"
        :disabled="
          !planned ||
          planning ||
          blocked ||
          (form.download === 'some' && !validChapters(form.chapters))
        "
        data-test="add-submit"
      >
        {{ t('provider_manga.add_dialog.add') }}
      </button>
    </template>
  </ModalShell>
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

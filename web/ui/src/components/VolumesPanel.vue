<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { coverFileURL } from '@/api/urls'
import type { VolumeEntry, VolumeList } from '@/api/schemas'
import CoverImg from '@/components/CoverImg.vue'
import DropMenu from '@/components/DropMenu.vue'
import FileChip from '@/components/FileChip.vue'
import FormModal from '@/components/FormModal.vue'
import LayoutDialog from '@/components/LayoutDialog.vue'
import LoadState from '@/components/LoadState.vue'
import ProviderMangaField from '@/components/ProviderMangaField.vue'
import ProviderName from '@/components/ProviderName.vue'
import TimeText from '@/components/TimeText.vue'
import { num, size } from '@/composables/format'
import { numberRanges } from '@/composables/leftOut'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a library manga's volumes (MANGA-149): each with its chapters, covers and file, what a lookup
// knows is missing, and how the files are laid out by them. Chapters are put in volumes from
// the chapters tab (ticked) or by a lookup
const props = defineProps<{ manga: number; title: string }>()
// tagged: the chapters' volumes changed
const emit = defineEmits<{ tagged: [] }>()
const st = useStatus()
const changes = useChanges()
const jobs = useJobs()
const action = useAction()
const plan = usePlan()
const providers = useProviders()
const path = computed(() => ({ params: { path: { id: props.manga } } }))
const list = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/volumes', path.value)),
  [() => props.manga, () => changes.version, () => jobs.finished]
)
const layout = computed(() => list.data.value?.layout ?? list.data.value?.default)
const canManage = computed(() => st.allows('POST /v1/library/mangas/{id}/volumes/tag'))
const canLayout = computed(() => st.allows('POST /v1/library/layout'))
const laidOut = computed(() => !!layout.value && layout.value.kind !== 'none')
const loaded = (l: VolumeList) => (list.data.value = l)

const lookupOpen = ref(false)
const from = ref({ provider: '', manga_id: '' })
async function lookup(other: boolean) {
  const r = await action.run(
    () =>
      ok(
        client.POST('/v1/library/mangas/{id}/volumes/lookup', {
          ...path.value,
          body: other ? { provider: from.value.provider, id: from.value.manga_id } : {}
        })
      ),
    (r) =>
      r.found
        ? t(
            'volumes.lookup.found',
            { n: r.found, provider: providers.name(r.used?.provider ?? '') },
            r.found
          )
        : t('volumes.lookup.none')
  )
  if (!r) return
  lookupOpen.value = false
  loaded(r)
  emit('tagged')
}
async function fetchCovers() {
  const r = await action.run(
    () => ok(client.POST('/v1/library/mangas/{id}/volumes/covers', { ...path.value, body: {} })),
    (r) =>
      r.added?.length
        ? t('covers.new_n', { n: r.added.length }, r.added.length)
        : t('covers.none_new')
  )
  if (r) await list.load()
}

// one volume's title and main cover
const editing = ref<VolumeEntry>()
const form = reactive({ title: '', cover: 0 })
const covers = useLoad(
  () =>
    editing.value
      ? ok(client.GET('/v1/library/mangas/{id}/covers', path.value))
      : Promise.resolve(undefined),
  [() => editing.value?.number]
)
// the volume's own first
const pickable = computed(() => {
  const own = editing.value?.covers ?? []
  return [...(covers.data.value?.covers ?? [])]
    .filter((c) => c.source !== 'page')
    .sort((a, b) => Number(own.includes(b.id)) - Number(own.includes(a.id)))
})
function edit(v: VolumeEntry) {
  form.title = v.title ?? ''
  form.cover = v.cover ?? 0
  editing.value = v
}
async function saveVolume() {
  const l = await action.run(() =>
    ok(
      client.PUT('/v1/library/mangas/{id}/volumes/info', {
        ...path.value,
        body: { number: editing.value!.number, title: form.title, cover: form.cover }
      })
    )
  )
  if (!l) return
  editing.value = undefined
  loaded(l)
}

const layoutOpen = ref(false)
// the layout as it is, applied to every volume or to one
function apply(volume?: number) {
  plan.open({
    title: t('volumes.layout.plan_title', { title: props.title }),
    verb: t('volumes.layout.verb'),
    run: change('POST', '/library/layout', {
      mangas: [props.manga],
      volumes: volume === undefined ? undefined : [volume],
      incomplete: volume !== undefined || undefined
    })
  })
}
// the volumes with nothing downloaded, only listed once asked for
const showAll = ref(false)
const empty = computed(() => (list.data.value?.volumes ?? []).filter((v) => !v.chapters.length))
const shown = computed(() =>
  showAll.value
    ? list.data.value?.volumes
    : list.data.value?.volumes.filter((v) => v.chapters.length)
)
const numbers = (v: VolumeEntry) => numberRanges(v.chapters.map((c) => c.number))
</script>

<template>
  <div data-test="volumes">
    <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
      <DropMenu v-if="canManage" data-test="lookup-menu">
        <template #toggle><i class="bi bi-search me-1" />{{ t('volumes.lookup.button') }}</template>
        <button
          class="dropdown-item"
          :disabled="action.busy.value"
          data-test="lookup-own"
          @click="lookup(false)"
        >
          {{ t('volumes.lookup.own') }}
        </button>
        <button class="opens dropdown-item" data-test="lookup-other" @click="lookupOpen = true">
          {{ t('volumes.lookup.elsewhere') }}
        </button>
      </DropMenu>
      <button
        v-if="canManage"
        class="btn btn-sm btn-outline-secondary"
        :title="t('volumes.covers_tip')"
        :disabled="action.busy.value || !list.data.value?.volumes.length"
        data-test="volume-covers"
        @click="fetchCovers"
      >
        <i class="bi bi-image me-1" />{{ t('volumes.covers') }}
      </button>
      <span v-if="action.busy.value" class="spinner-border spinner-border-sm text-secondary" />
      <span v-else-if="list.data.value?.checked" class="small text-secondary"
        >{{ t('volumes.lookup.checked') }} <TimeText :at="list.data.value.checked"
      /></span>
      <div v-if="layout" class="d-flex align-items-center gap-2 ms-auto">
        <button
          v-if="canManage"
          class="opens btn btn-sm btn-outline-secondary"
          :title="t('volumes.layout.tip')"
          data-test="open-layout"
          @click="layoutOpen = true"
        >
          <i class="bi bi-layout-text-sidebar me-1" />{{
            t('volumes.layout.button', { kind: t(`volumes.layout.kind.${layout.kind}`) })
          }}
        </button>
        <button
          v-if="canLayout && laidOut"
          class="opens btn btn-sm btn-outline-primary"
          :title="t('volumes.layout.apply_tip')"
          data-test="apply-layout"
          @click="apply()"
        >
          {{ t('volumes.layout.apply') }}
        </button>
      </div>
    </div>
    <LoadState
      :loading="list.loading.value && !list.data.value"
      :error="list.error.value"
      :empty="list.data.value && !list.data.value.volumes.length"
      :empty-text="t('volumes.none')"
    />
    <ul v-if="list.data.value" class="list-group small">
      <li
        v-for="v in shown"
        :key="v.number"
        class="list-group-item px-2 py-1 d-flex align-items-center gap-2"
        data-test="volume"
      >
        <CoverImg size="thumb" :src="v.cover ? coverFileURL(manga, v.cover) : undefined" />
        <div class="min-w-0 flex-grow-1">
          <div class="text-break">
            <span class="fw-semibold">{{ t('volumes.volume', { n: num(v.number) }) }}</span
            ><template v-if="v.title">: {{ v.title }}</template>
            <span v-if="v.chapters.length" class="text-secondary ms-2">{{
              t('volumes.chapters', { chapters: numbers(v) })
            }}</span>
          </div>
          <div class="d-flex flex-wrap align-items-center gap-1">
            <span
              v-if="v.missing?.length"
              class="badge text-bg-warning"
              data-test="volume-missing"
              >{{
                t('volumes.missing', { chapters: numberRanges(v.missing.map((c) => c.number)) })
              }}</span
            >
            <span v-else-if="v.complete" class="badge text-bg-success">{{
              t('volumes.complete')
            }}</span>
            <span v-else class="badge text-bg-light border" :title="t('volumes.latest_tip')">{{
              t('volumes.latest')
            }}</span>
            <span
              v-if="v.chapters.some((c) => c.source === 'manual')"
              class="badge text-bg-light border"
              :title="t('volumes.manual_tip')"
              ><i class="bi bi-hand-index me-1" />{{ t('volumes.manual') }}</span
            >
            <FileChip v-if="v.file" :path="v.file.file" />
            <span v-if="v.file?.packed" class="badge text-bg-secondary">{{
              t('volumes.packed')
            }}</span>
            <span
              v-if="v.stale"
              class="badge text-bg-warning"
              :title="t('volumes.stale_tip')"
              data-test="volume-stale"
              >{{ t('volumes.stale') }}</span
            >
            <span v-if="v.size" class="text-secondary">{{ size(v.size) }}</span>
          </div>
        </div>
        <div class="d-flex gap-1 flex-shrink-0">
          <button
            v-if="canLayout && laidOut && v.chapters.length && (!v.file || v.stale)"
            class="opens btn btn-sm btn-outline-primary py-0"
            :title="t('volumes.layout.one_tip')"
            data-test="apply-volume"
            @click="apply(v.number)"
          >
            {{ t('volumes.layout.apply_one') }}
          </button>
          <button
            v-if="canManage"
            class="opens btn btn-sm btn-outline-secondary py-0"
            data-test="edit-volume"
            @click="edit(v)"
          >
            {{ t('volumes.edit') }}
          </button>
        </div>
      </li>
      <li
        v-if="list.data.value.loose.length"
        class="list-group-item px-2 py-1 text-secondary"
        data-test="volume-loose"
      >
        {{ t('volumes.loose') }}:
        {{ numberRanges(list.data.value.loose.map((c) => c.number)) }}
      </li>
      <li v-if="empty.length" class="list-group-item p-0">
        <button
          type="button"
          class="btn btn-sm w-100 text-start text-secondary px-2 py-1"
          :aria-expanded="showAll"
          data-test="volumes-empty"
          @click="showAll = !showAll"
        >
          <i class="bi me-1" :class="showAll ? 'bi-chevron-up' : 'bi-chevron-down'" />{{
            t('volumes.empty', { n: empty.length }, empty.length)
          }}
        </button>
      </li>
    </ul>

    <LayoutDialog
      :open="layoutOpen"
      :mangas="[manga]"
      :title="title"
      :list="list.data.value"
      @close="layoutOpen = false"
      @saved="loaded"
    />
    <FormModal
      :title="t('volumes.lookup.title', { title })"
      :open="lookupOpen"
      :submit-text="t('plan.verb.look_up')"
      :disabled="!from.manga_id"
      :busy="action.busy.value"
      size="medium"
      tall
      data-test="lookup-dialog"
      @close="lookupOpen = false"
      @submit="lookup(true)"
    >
      <p class="small text-secondary">
        {{ t('volumes.lookup.help')
        }}<template v-if="list.data.value?.from?.provider">
          {{ t('volumes.lookup.now') }} <ProviderName :id="list.data.value.from.provider"
        /></template>
      </p>
      <ProviderMangaField v-model="from" :title="title" />
    </FormModal>
    <FormModal
      :title="t('volumes.edit_title', { n: num(editing?.number ?? 0), title })"
      :open="!!editing"
      :submit-text="t('plan.verb.save')"
      :busy="action.busy.value"
      size="medium"
      data-test="volume-dialog"
      @close="editing = undefined"
      @submit="saveVolume"
    >
      <label class="form-label small mb-1" for="vol-title">{{ t('volumes.title_field') }}</label>
      <input
        id="vol-title"
        v-model.trim="form.title"
        class="form-control form-control-sm mb-3"
        data-test="volume-title"
      />
      <div class="small mb-1">{{ t('volumes.main_cover') }}</div>
      <div class="d-flex flex-wrap gap-2">
        <button
          v-for="c in pickable"
          :key="c.id"
          type="button"
          class="btn p-0 border border-2"
          :class="form.cover === c.id ? 'border-primary' : 'border-transparent'"
          :aria-pressed="form.cover === c.id"
          data-test="volume-cover"
          @click="form.cover = c.id"
        >
          <CoverImg size="pick" :src="coverFileURL(manga, c.id)" />
          <span class="d-block small text-secondary">{{
            c.volume ? t('volumes.volume', { n: num(c.volume) }) : '–'
          }}</span>
        </button>
        <span v-if="covers.data.value && !pickable.length" class="small text-secondary">{{
          t('covers.none')
        }}</span>
      </div>
    </FormModal>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { coverFileURL } from '@/api/urls'
import type { VolumeChapterRef, VolumeEntry, VolumeList } from '@/api/schemas'
import CoverImg from '@/components/CoverImg.vue'
import DropMenu from '@/components/DropMenu.vue'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import ProviderName from '@/components/ProviderName.vue'
import SettingLink from '@/components/SettingLink.vue'
import TimeText from '@/components/TimeText.vue'
import VolumeBuilder from '@/components/VolumeBuilder.vue'
import VolumePreview from '@/components/VolumePreview.vue'
import VolumeRow from '@/components/VolumeRow.vue'
import VolumeLookupDialog from '@/components/VolumeLookupDialog.vue'
import type { ColumnDef } from '@/composables/useColumns'
import type { DownloadChapters } from '@/composables/chapterDownload'
import { byEdition, languageName, num } from '@/composables/format'
import { numberRanges } from '@/composables/leftOut'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a library manga's volumes (MANGA-149): each with its chapters, covers and file, what a lookup
// knows is missing (downloaded from here), and how the files are laid out by them. Chapters
// are put in volumes from the chapters tab (ticked), from a volume here or by a lookup
const props = defineProps<{
  manga: number
  title: string
  lookup?: boolean
  download?: DownloadChapters
  // chapters can be got from a provider picked in the page's dialog
  canOther?: boolean
  // goes up when the chapters' volumes changed outside
  fresh?: number
  // the chapters' columns in a volume
  cols?: ColumnDef[]
  // the volume to open, on this chapter
  show?: { volume: number; path: string }
}>()
// a downloaded chapter's row
defineSlots<{ chapter?(p: { path: string }): unknown }>()
// lookup: opened on the lookup; tagged: the chapters' volumes changed; set: put these in
// another volume (their volume now)
const emit = defineEmits<{
  tagged: []
  set: [chapters: VolumeChapterRef[], now?: number]
  other: [chapters: VolumeChapterRef[]]
  // the volume files setting; a volume's covers in their tab
  layout: []
  covers: [volume: number]
}>()
const st = useStatus()
const changes = useChanges()
const jobs = useJobs()
const action = useAction()
const plan = usePlan()
const path = computed(() => ({ params: { path: { id: props.manga } } }))
const list = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/volumes', path.value)),
  [() => props.manga, () => changes.version, () => jobs.finished, () => props.fresh]
)
const layout = computed(() => list.data.value?.layout ?? list.data.value?.default)
const canManage = computed(() => st.allows('POST /v1/library/mangas/{id}/volumes/tag'))
const canLanguage = computed(() => st.allows('PUT /v1/config/{key}'))
const canLayout = computed(() => st.allows('POST /v1/library/layout'))
const laidOut = computed(() => !!layout.value && layout.value.kind !== 'none')
const loaded = (l: VolumeList) => (list.data.value = l)
const canDismiss = computed(() => st.allows('POST /v1/health/dismiss'))
async function dismiss(key: string) {
  const r = await action.run(
    () => ok(client.POST('/v1/health/dismiss', { body: { dismiss: [key] } })),
    t('volumes.misplaced.dismissed')
  )
  if (r) await list.load()
}

const lookupOpen = ref(props.lookup ?? false)
function used(l: VolumeList) {
  lookupOpen.value = false
  loaded(l)
  emit('tagged')
}
// the volumes with chapters; none given to the server is every one
const withChapters = computed(() =>
  (list.data.value?.volumes ?? []).filter((v) => v.chapters.length).map((v) => v.number)
)
const noCovers = computed(() => action.busy.value || !list.data.value?.volumes.length)
async function fetchCovers(volumes?: number[]) {
  const r = await action.run(
    () =>
      ok(
        client.POST('/v1/library/mangas/{id}/volumes/covers', {
          ...path.value,
          body: { volumes }
        })
      ),
    (r) =>
      (r.added?.length
        ? t('covers.new_n', { n: r.added.length }, r.added.length)
        : t('covers.none_new')) +
      (r.other
        ? `. ${t('volumes.covers_other', { n: r.other, language: list.data.value?.from?.locale }, r.other)}`
        : '')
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
// the volume's own first, the best of them first
const pickable = computed(() => {
  const own = editing.value?.covers ?? []
  return [...(covers.data.value?.covers ?? [])]
    .filter((c) => c.source !== 'page')
    .sort(
      (a, b) =>
        Number(own.includes(b.id)) - Number(own.includes(a.id)) ||
        byEdition(list.data.value?.language)(a, b)
    )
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

const previewing = ref<number>()
const previewed = computed(() =>
  list.data.value?.volumes.find((v) => v.number === previewing.value)
)

// the volumes that aren't as the layout says; one made by hand is left alone
const behind = computed(
  () =>
    (list.data.value?.volumes ?? []).filter((v) => v.on_disk === 'ready' || (v.stale && !v.make))
      .length
)
// a volume's file made by hand
const building = ref<number>()
const built = computed(() => list.data.value?.volumes.find((v) => v.number === building.value))
// its file's chapters put back as files of their own
function takeApart(v: VolumeEntry) {
  plan.open({
    title: t('volumes.apart.title', { n: num(v.number), title: props.title }),
    verb: t('volumes.apart.verb'),
    run: change('POST', '/library/layout', {
      mangas: [props.manga],
      volumes: [v.number],
      layout: { kind: 'flat' }
    })
  })
}
// the files made to follow the layout as it is, every volume's or one's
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
const empty = computed(() =>
  (list.data.value?.volumes ?? []).filter((v) => !v.chapters.length && !v.misplaced)
)
const shown = computed(() =>
  showAll.value
    ? list.data.value?.volumes
    : list.data.value?.volumes.filter((v) => v.chapters.length || v.misplaced)
)
</script>

<template>
  <div data-test="volumes">
    <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
      <button
        v-if="canManage"
        class="opens btn btn-sm btn-outline-primary"
        :title="t('volumes.lookup.tip')"
        data-test="lookup-volumes"
        @click="lookupOpen = true"
      >
        <i class="bi bi-search me-1" />{{ t('volumes.lookup.button') }}
      </button>
      <DropMenu
        v-if="canManage"
        :title="t('volumes.covers_tip')"
        toggle-test="volume-covers"
        :toggle-class="`btn btn-sm btn-outline-secondary${noCovers ? ' disabled' : ''}`"
        :inert="noCovers"
      >
        <template #toggle><i class="bi bi-image me-1" />{{ t('volumes.covers') }}</template>
        <button
          type="button"
          class="dropdown-item small"
          role="menuitem"
          :disabled="!withChapters.length"
          data-test="covers-with-chapters"
          @click="fetchCovers(withChapters)"
        >
          {{ t('volumes.covers_with') }}
        </button>
        <button
          type="button"
          class="dropdown-item small"
          role="menuitem"
          data-test="covers-every"
          @click="fetchCovers()"
        >
          {{ t('volumes.covers_every') }}
        </button>
      </DropMenu>
      <span v-if="action.busy.value" class="spinner-border spinner-border-sm text-secondary" />
      <span v-else-if="list.data.value?.checked" class="small text-secondary"
        >{{ t('volumes.lookup.checked') }}&#32;<TimeText :at="list.data.value.checked" />&#32;<span
          v-if="list.data.value.site && list.data.value.language"
          :title="t('volumes.languages.tip')"
          data-test="volumes-language"
          ><i18n-t keypath="volumes.languages.counts" scope="global"
            ><template #site><ProviderName :id="list.data.value.site" /></template
            ><template #language
              ><SettingLink v-if="canLanguage" setting="providers.filter.language">{{
                languageName(list.data.value.language)
              }}</SettingLink
              ><b v-else>{{ languageName(list.data.value.language) }}</b></template
            ></i18n-t
          ></span
        ></span
      >
      <div v-if="layout" class="d-flex align-items-center gap-2 ms-auto">
        <button
          v-if="canManage"
          class="opens btn btn-sm btn-outline-secondary"
          :title="t('volumes.layout.tip')"
          data-test="open-layout"
          @click="emit('layout')"
        >
          <i class="bi bi-layout-text-sidebar me-1" />{{
            t('volumes.layout.button', { kind: t(`volumes.layout.kind.${layout.kind}`) })
          }}
        </button>
        <button
          v-if="canLayout && laidOut"
          class="opens btn btn-sm"
          :class="behind ? 'btn-outline-primary' : 'btn-outline-secondary'"
          :title="
            [
              behind && t('volumes.layout.apply_n_tip', { n: behind }, behind),
              t(`volumes.layout.apply_tips.${layout.kind}`)
            ]
              .filter(Boolean)
              .join(' ')
          "
          data-test="apply-layout"
          @click="apply()"
        >
          {{ behind ? t('volumes.layout.apply_n', { n: behind }) : t('volumes.layout.apply') }}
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
      <VolumeRow
        v-for="v in shown"
        :key="v.number"
        :manga="manga"
        :volume="v"
        :can-manage="canManage"
        :can-apply="canLayout && layout?.kind === 'folders'"
        :can-file="canLayout"
        :download="download"
        :can-other="canOther"
        :cols="cols"
        :site="list.data.value.site"
        :show="show?.volume === v.number ? show.path : undefined"
        @other="(c) => emit('other', c)"
        :can-dismiss="canDismiss"
        @dismiss="dismiss"
        @edit="edit(v)"
        @apply="apply(v.number)"
        @preview="previewing = v.number"
        @file="building = v.number"
        @apart="takeApart(v)"
        @set="(c) => emit('set', c, v.number)"
        ><template v-if="$slots.chapter" #chapter="p"><slot name="chapter" v-bind="p" /></template
      ></VolumeRow>
      <li
        v-if="list.data.value.loose.length"
        class="list-group-item px-2 py-1 text-secondary d-flex align-items-center gap-2"
        data-test="volume-loose"
      >
        <span class="flex-grow-1"
          >{{ t('volumes.loose') }}:
          {{ numberRanges(list.data.value.loose.map((c) => c.number)) }}</span
        >
        <button
          v-if="canManage"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0"
          data-test="set-volume-loose"
          @click="
            emit(
              'set',
              list.data.value.loose.map(({ number, apart }) => ({ number, apart }))
            )
          "
        >
          {{ t('library.chapters.set_volume') }}
        </button>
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

    <VolumePreview
      v-if="previewed"
      open
      :manga="manga"
      :title="t('volumes.preview.title', { n: num(previewed.number), title })"
      :book="previewed.book"
      @close="previewing = undefined"
    />
    <VolumeBuilder
      v-if="built && layout"
      open
      :manga="manga"
      :title="title"
      :volume="built"
      :layout="layout"
      @close="building = undefined"
    />
    <VolumeLookupDialog
      :open="lookupOpen && !!list.data.value"
      :manga="manga"
      :title="title"
      :list="list.data.value"
      @close="lookupOpen = false"
      @used="used"
    />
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
      <div class="d-flex align-items-center gap-2 small mb-1">
        {{ t('volumes.main_cover') }}
        <button
          v-if="editing?.covers?.length"
          type="button"
          class="btn btn-sm btn-outline-secondary py-0"
          data-test="volume-all-covers"
          @click="emit('covers', editing.number)"
        >
          <i class="bi bi-images me-1" />{{ t('volumes.all_covers') }}
        </button>
      </div>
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
          <span v-if="c.locale || c.kind" class="d-block small text-secondary">{{
            [c.locale, c.kind].filter(Boolean).join(' · ')
          }}</span>
          <span v-if="c.width" class="d-block small text-secondary"
            >{{ c.width }}×{{ c.height }}</span
          >
        </button>
        <span v-if="covers.data.value && !pickable.length" class="small text-secondary">{{
          t('covers.none')
        }}</span>
      </div>
    </FormModal>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive, ref, watch } from 'vue'
import client, { fetchJSON, ok } from '@/api/client'
import { change } from '@/api/changes'
import { coverFileURL } from '@/api/urls'
import type { CoverFetch, CoverList, LibraryCover } from '@/api/schemas'
import AddCoversDialog from '@/components/AddCoversDialog.vue'
import CoverBadges from '@/components/CoverBadges.vue'
import CoverImg from '@/components/CoverImg.vue'
import CoverMeta from '@/components/CoverMeta.vue'
import FilterBox from '@/components/FilterBox.vue'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import QuickPick from '@/components/QuickPick.vue'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import SelectBox from '@/components/SelectBox.vue'
import SelectionBar from '@/components/SelectionBar.vue'
import SettingLink from '@/components/SettingLink.vue'
import TickList from '@/components/TickList.vue'
import ViewSwitch from '@/components/ViewSwitch.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useSelection } from '@/composables/useSelection'
import { byEdition, byQuality, languageName, num, sourceNames } from '@/composables/format'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a library manga's covers (MANGA-124): every one it had, kept in its folder's .covers/;
// "Use this" makes one its cover file (a plan, undoable), Add covers gets new ones (its
// sources' at once, or picked), Upload keeps a custom one, the precedence says which new one a fetch makes the cover
const props = defineProps<{
  manga: number
  title: string
  // opened on this volume's
  volume?: number
}>()
// active: the cover.jpg's hash, after it changed
const emit = defineEmits<{ active: [hash: string] }>()
const st = useStatus()
const plan = usePlan()
const action = useAction()
const providers = useProviders()
void providers.load()
const canSetVolume = computed(() => st.allows('PUT /v1/library/mangas/{id}/covers/volume'))
const canDelete = computed(() => st.allows('POST /v1/library/mangas/{id}/covers/delete'))
const path = computed(() => ({ params: { path: { id: props.manga } } }))
const changes = useChanges()
const covers = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/covers', path.value)),
  [() => props.manga, () => changes.version]
)

// sorted by volume, the same volume's covers are side by side, its main one first
const sort = ref<'newest' | 'quality' | 'volume'>(props.volume ? 'volume' : 'newest')
// the manga's own to pick from (the one in use, whatever it is), or its volumes'
const part = ref<string>(props.volume ? 'volumes' : 'manga')
const inPart = (c: LibraryCover, p: string) =>
  p === 'volumes' ? !!c.volume : !c.volume || !!c.active
const partOf = (p: string) => (covers.data.value?.covers ?? []).filter((c) => inPart(c, p))
const list = computed(() => partOf(part.value))
const parts = computed(() =>
  ['manga', 'volumes'].map((p) => ({
    value: p,
    label: `${t(`covers.part.${p}`)} ${partOf(p).length}`
  }))
)
watch(part, (p) => {
  sel.clear()
  showAll()
  sort.value = p === 'volumes' ? 'volume' : 'newest'
})
// the volumes, for their main cover
const volumes = useLoad(
  () =>
    part.value === 'volumes' && st.allows('GET /v1/library/mangas/{id}/volumes')
      ? ok(client.GET('/v1/library/mangas/{id}/volumes', path.value))
      : Promise.resolve(undefined),
  [part, () => props.manga, () => covers.data.value]
)
const volumeOf = (c: LibraryCover) =>
  volumes.data.value?.volumes?.find((v) => v.number === c.volume)
const isMain = (c: LibraryCover) => !!c.volume && volumeOf(c)?.cover === c.id
const canMain = computed(() => st.allows('PUT /v1/library/mangas/{id}/volumes/info'))
async function makeMain(c: LibraryCover) {
  const v = volumeOf(c)!
  const l = await action.run(() =>
    ok(
      client.PUT('/v1/library/mangas/{id}/volumes/info', {
        ...path.value,
        body: { number: v.number, title: v.title, cover: c.id }
      })
    )
  )
  if (l) volumes.data.value = l
}
const sorted = computed(() => {
  const list = [...partOf(part.value)]
  if (sort.value === 'quality') return list.sort(byQuality)
  if (sort.value === 'volume')
    return list.sort(
      (a, b) =>
        (a.volume ?? 0) - (b.volume ?? 0) ||
        Number(isMain(b)) - Number(isMain(a)) ||
        byEdition(volumes.data.value?.language)(a, b)
    )
  return list
})

// what the filter ticks, each a group even when every cover has the same value
const text = ref('')
const facetKeys = ['volume', 'source', 'locale', 'kind'] as const
type Facet = (typeof facetKeys)[number]
const off = reactive<Record<Facet, string[]>>({ volume: [], source: [], locale: [], kind: [] })
const valueOf = (c: LibraryCover, key: Facet) => String(c[key] ?? (key === 'volume' ? 0 : ''))
const volumeLabel = (v: number) =>
  v ? t('volumes.volume', { n: num(v) }) : t('covers.whole_manga')
function facetLabel(key: Facet, c: LibraryCover) {
  if (key === 'volume') return volumeLabel(c.volume ?? 0)
  if (key === 'source') return sourceName(c) || providers.name(c.source)
  return c[key] || t('covers.unset')
}
const facetTitles = {
  volume: 'covers.volume',
  source: 'covers.source',
  locale: 'covers.language',
  kind: 'covers.type'
}
const facets = computed(() =>
  facetKeys.map((key) => {
    const options = new Map<string, { value: string; label: string; count: number }>()
    for (const c of list.value) {
      const value = valueOf(c, key)
      const o = options.get(value) ?? { value, label: facetLabel(key, c), count: 0 }
      o.count++
      options.set(value, o)
    }
    return {
      key,
      title: t(facetTitles[key]),
      options: [...options.values()].sort((a, b) =>
        a.value.localeCompare(b.value, undefined, { numeric: true })
      )
    }
  })
)
const shown = computed(() => {
  const q = text.value.trim().toLowerCase()
  return sorted.value.filter(
    (c) =>
      facetKeys.every((key) => !off[key].includes(valueOf(c, key))) &&
      facetKeys
        .map((key) => (key === 'locale' || key === 'kind' ? c[key] : facetLabel(key, c)))
        .join(' ')
        .toLowerCase()
        .includes(q)
  )
})
function clearFilter() {
  for (const key of facetKeys) off[key] = []
}
function showAll() {
  text.value = ''
  clearFilter()
}
const sel = useSelection(shown, (c) => c.id)
// only the asked volume's, the filter's Clear shows the rest
watch(
  () => props.volume && covers.data.value,
  (l, old) => {
    if (!l || old) return
    off.volume = [...new Set(partOf('volumes').map((c) => valueOf(c, 'volume')))].filter(
      (v) => v !== String(props.volume)
    )
  },
  { immediate: true }
)
const picked = computed(() => shown.value.filter((c) => sel.has(c)))

const precedence = ref('')
const order = ref('')
watch(covers.data, (l) => {
  const p = l?.precedence ?? ''
  precedence.value = !p || p === 'pinned' || p === 'newest' ? p : 'order'
  order.value = precedence.value === 'order' ? p : ''
})

function sourceName(c: LibraryCover): string {
  if (c.source === 'custom') return t('covers.uploaded')
  if (c.source === 'page') return t('covers.page')
  if (c.source === 'file') return t('covers.folder')
  return sourceNames[c.source] ?? ''
}

function loaded(l: CoverList) {
  covers.data.value = l
}

async function fetched(r: CoverFetch) {
  await covers.load()
  if (r.active) emit('active', covers.data.value?.covers.find((c) => c.id === r.active)?.hash ?? '')
}

const fileInput = ref<HTMLInputElement>()
async function upload(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  await action.run(
    () =>
      fetchJSON<LibraryCover>(`/api/v1/library/mangas/${props.manga}/covers`, {
        method: 'POST',
        body: file,
        headers: { 'Content-Type': 'application/octet-stream' }
      }),
    t('covers.upload_done')
  )
  if (fileInput.value) fileInput.value.value = ''
  await covers.load()
}

async function savePrecedence() {
  const p = precedence.value === 'order' ? order.value : precedence.value
  if (precedence.value === 'order' && !p.trim()) return
  const r = await action.run(
    () =>
      ok(
        client.PUT('/v1/library/mangas/{id}/covers/precedence', {
          ...path.value,
          body: { precedence: p }
        })
      ),
    t('covers.precedence_saved')
  )
  if (r) loaded(r)
}

// the volume, language and type of the covers in tagging: one's own to edit, or several's
const tagging = ref<LibraryCover[]>()
const bulk = computed(() => (tagging.value?.length ?? 0) > 1)
// undefined: left as each has it
const tags = reactive<Record<'volume' | 'locale' | 'kind', string | undefined>>({
  volume: undefined,
  locale: undefined,
  kind: undefined
})
function openTags(list: LibraryCover[]) {
  const c = list.length === 1 ? list[0] : undefined
  Object.assign(tags, {
    volume: c && String(c.volume ?? ''),
    locale: c && (c.locale ?? ''),
    kind: c && (c.kind ?? '')
  })
  tagging.value = list
}
const keep = computed(() =>
  bulk.value ? [{ value: undefined, label: t('covers.left_as_is') }] : []
)
const volumeOptions = computed(() => {
  const numbers = [
    ...(volumes.data.value?.volumes ?? []).map((v) => v.number),
    ...(covers.data.value?.covers ?? []).map((c) => c.volume ?? 0)
  ]
  return [
    ...keep.value,
    { value: '', label: t('covers.whole_manga') },
    ...[...new Set(numbers)]
      .filter(Boolean)
      .sort((a, b) => a - b)
      .map((n) => ({ value: String(n), label: num(n) }))
  ]
})
// the languages covers usually come in, as MangaDex writes them; the library's own go first
const LANGUAGES = ['en', 'ja', 'es', 'es-la', 'pt-br', 'fr', 'de', 'it', 'ko', 'zh', 'zh-hk', 'ru']
const KINDS = ['special', 'deluxe', 'limited', 'alternate']
const localeOptions = computed(() => [
  ...keep.value,
  { value: '', label: t('covers.unset') },
  ...[...new Set([...(covers.data.value?.locales ?? []), ...LANGUAGES])].map((l) => ({
    value: l,
    label: languageName(l),
    tip: l
  }))
])
const kindOptions = computed(() => [
  ...keep.value,
  { value: '', label: t('covers.regular') },
  ...[...new Set([...(covers.data.value?.kinds ?? []), ...KINDS])].map((k) => ({
    value: k,
    label: k
  }))
])
function tagsBody() {
  const list = tagging.value!
  let volume = tags.volume === undefined ? undefined : Number(tags.volume) || 0
  // a volume left as it was isn't marked as set by hand
  if (!bulk.value && volume === (list[0]!.volume ?? 0)) volume = undefined
  const set = { volume, locale: tags.locale, kind: tags.kind }
  return bulk.value ? { covers: list.map((c) => c.id), ...set } : { cover: list[0]!.id, ...set }
}
async function saveTags() {
  const r = await action.run(() =>
    ok(client.PUT('/v1/library/mangas/{id}/covers/volume', { ...path.value, body: tagsBody() }))
  )
  if (!r) return
  tagging.value = undefined
  await covers.load()
}

function remove(list: LibraryCover[]) {
  // the one in use stays: not counted
  const n = list.filter((c) => !c.active).length || list.length
  plan.open({
    title: t('covers.delete_title', { title: props.title, n }, n),
    verb: t('plan.verb.delete'),
    run: change('POST', `/library/mangas/${props.manga}/covers/delete`, {
      covers: list.map((c) => c.id)
    }),
    onApplied: () => {
      sel.clear()
      covers.load()
    }
  })
}

const adding = ref(false)
async function useFound(c: LibraryCover) {
  adding.value = false
  await covers.load()
  use(c)
}

function use(c: LibraryCover) {
  plan.open({
    title: t('covers.use_title', { title: props.title }),
    verb: t('plan.verb.use'),
    run: change('POST', `/library/mangas/${props.manga}/covers/use`, { cover: c.id }),
    onApplied: () => {
      covers.load()
      emit('active', c.hash)
    }
  })
}
</script>

<template>
  <div data-test="covers">
    <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
      <button
        v-if="st.allows('POST /v1/library/mangas/{id}/covers/from')"
        class="opens btn btn-sm btn-outline-primary"
        data-test="open-add-covers"
        :title="t('covers.add.tip')"
        :disabled="action.busy.value"
        @click="adding = true"
      >
        <i class="bi bi-plus-lg me-1" />{{ t('covers.add.button') }}
      </button>
      <template v-if="st.allows('POST /v1/library/mangas/{id}/covers')">
        <input
          ref="fileInput"
          type="file"
          accept="image/jpeg,image/png,image/gif,image/webp"
          class="d-none"
          data-test="upload-cover"
          @change="upload"
        />
        <button
          class="btn btn-sm btn-outline-secondary"
          :title="t('covers.upload_tip')"
          :disabled="action.busy.value"
          @click="fileInput?.click()"
        >
          <i class="bi bi-upload me-1" />{{ t('covers.upload') }}
        </button>
      </template>
      <ViewSwitch
        v-if="partOf('volumes').length"
        v-model="part"
        :aria-label="t('covers.part.label')"
        :options="parts"
        data-test="covers-part"
      />
      <select
        v-if="list.length > 1"
        v-model="sort"
        class="form-select form-select-sm w-auto"
        :aria-label="t('covers.sort.label')"
        :title="t('covers.sort.label')"
        data-test="cover-sort"
      >
        <option value="newest">{{ t('covers.sort.newest') }}</option>
        <option value="quality">{{ t('covers.sort.quality') }}</option>
        <option v-if="part === 'volumes'" value="volume">{{ t('covers.sort.volume') }}</option>
      </select>
      <FilterBox
        v-if="list.length > 1"
        v-model="text"
        style="width: 23rem"
        :fields="t('covers.filter_fields')"
        :active="facetKeys.filter((key) => off[key].length).length"
        @clear="clearFilter"
      >
        <div v-for="f in facets" :key="f.key" :data-test="`cover-filter-${f.key}`">
          <h6 class="dropdown-header px-0">{{ f.title }}</h6>
          <TickList :options="f.options" :off="off[f.key]" @set="(v) => (off[f.key] = v)" />
        </div>
      </FilterBox>
      <label
        v-if="(canSetVolume || canDelete) && shown.length > 1"
        class="d-flex align-items-center gap-1 small"
      >
        <SelectAllCheckbox class="m-0" :sel="sel" />{{ t('app.select_all') }}
      </label>
      <div
        v-if="
          part === 'manga' &&
          covers.data.value &&
          st.allows('PUT /v1/library/mangas/{id}/covers/precedence')
        "
        class="d-flex align-items-center gap-1 ms-auto small"
      >
        <label for="cover-precedence" class="text-secondary" :title="t('covers.precedence_tip')">{{
          t('covers.precedence')
        }}</label>
        <select
          id="cover-precedence"
          v-model="precedence"
          class="form-select form-select-sm w-auto"
          data-test="cover-precedence"
          @change="precedence !== 'order' && savePrecedence()"
        >
          <option value="">{{ t('covers.default', { value: covers.data.value.default }) }}</option>
          <option value="pinned">{{ t('covers.pinned') }}</option>
          <option value="newest">{{ t('covers.newest') }}</option>
          <option value="order">{{ t('covers.order') }}</option>
        </select>
        <SettingLink v-if="!precedence" setting="download.manga.cover_precedence">{{
          t('covers.change_default')
        }}</SettingLink>
        <template v-if="precedence === 'order'">
          <input
            v-model.trim="order"
            class="form-control form-control-sm w-auto"
            :placeholder="t('covers.order_placeholder')"
            :title="t('covers.order_tip')"
            @keyup.enter="savePrecedence"
          />
          <button
            class="btn btn-sm btn-outline-primary"
            :disabled="action.busy.value || !order"
            @click="savePrecedence"
          >
            {{ t('covers.save') }}
          </button>
        </template>
      </div>
    </div>
    <AddCoversDialog
      v-if="adding"
      :manga="manga"
      :title="title"
      @close="adding = false"
      @fetched="fetched"
      @added="covers.load()"
      @use="useFound"
    />
    <FormModal
      :title="bulk ? t('covers.tags_title_n', { n: tagging!.length }) : t('covers.tags_title')"
      :open="!!tagging"
      :submit-text="t('plan.verb.set')"
      :busy="action.busy.value"
      size="medium"
      data-test="cover-volume-dialog"
      @close="tagging = undefined"
      @submit="saveTags"
    >
      <div class="d-flex align-items-center gap-3 mb-3">
        <template v-if="bulk">
          <CoverImg
            v-for="c in tagging!.slice(0, 8)"
            :key="c.id"
            class="tagged"
            size="pick"
            :src="coverFileURL(manga, c.id)"
          />
          <span v-if="tagging!.length > 8" class="text-secondary">+{{ tagging!.length - 8 }}</span>
        </template>
        <template v-else-if="tagging">
          <CoverImg size="pick" :src="coverFileURL(manga, tagging[0]!.id)" />
          <CoverMeta :cover="tagging[0]!" :main="isMain(tagging[0]!)" />
        </template>
      </div>
      <QuickPick
        v-model="tags.volume"
        :label="t('covers.volume')"
        :options="volumeOptions"
        :other="t('covers.other_volume')"
        number
        test="cover-volume-number"
      />
      <QuickPick
        v-model="tags.locale"
        :label="t('covers.language')"
        :options="localeOptions"
        :other="t('covers.other_language')"
        test="cover-locale"
      />
      <QuickPick
        v-model="tags.kind"
        :label="t('covers.type')"
        :options="kindOptions"
        :other="t('covers.other_type')"
        test="cover-kind"
      />
    </FormModal>
    <SelectionBar
      v-if="sel.selected.value.size"
      :count="sel.selected.value.size"
      :marks="false"
      @unselect="sel.clear()"
    >
      <button
        v-if="canSetVolume"
        type="button"
        class="opens btn btn-sm btn-outline-primary"
        data-test="tag-selected"
        @click="openTags(picked)"
      >
        <i class="bi bi-tags me-1" />{{ t('covers.set_tags') }}
      </button>
      <button
        v-if="canDelete"
        type="button"
        class="opens btn btn-sm btn-outline-danger"
        data-test="delete-selected"
        @click="remove(picked)"
      >
        <i class="bi bi-trash me-1" />{{ t('covers.delete') }}
      </button>
    </SelectionBar>
    <LoadState
      :loading="covers.loading.value && !covers.data.value"
      :error="covers.error.value"
      :empty="covers.data.value && !list.length"
      :empty-text="t('covers.none')"
    />
    <div
      v-if="list.length && !shown.length"
      class="d-flex align-items-center gap-2 text-secondary small"
      data-test="covers-filtered-out"
    >
      {{ t('covers.filtered_out') }}
      <button type="button" class="btn btn-sm btn-outline-secondary" @click="showAll">
        {{ t('filter.clear') }}
      </button>
    </div>
    <div class="row row-cols-2 row-cols-sm-3 row-cols-md-4 row-cols-lg-5 row-cols-xl-6 g-2">
      <div v-for="c in shown" :key="c.id" class="col" data-test="cover">
        <div class="card h-100" :class="{ 'border-primary': c.active }">
          <div class="position-relative">
            <CoverImg :src="coverFileURL(manga, c.id)" size="card" />
            <SelectBox
              v-if="canSetVolume || canDelete"
              class="position-absolute top-0 start-0 m-1"
              :sel="sel"
              :row="c"
              :aria-label="t('covers.select')"
              data-test="select-cover"
            />
            <!-- opposite the checkbox: in the text they'd take a line of their own -->
            <CoverBadges
              class="position-absolute top-0 end-0 m-1 ms-5 justify-content-end"
              :cover="c"
              :main="isMain(c)"
            />
          </div>
          <div class="card-body d-flex flex-column gap-1 p-2">
            <CoverMeta :cover="c" plain />
            <div class="cover-actions d-flex flex-wrap align-items-center gap-1 mt-auto">
              <button
                v-if="canMain && volumeOf(c) && !isMain(c)"
                type="button"
                class="btn btn-sm btn-outline-secondary py-0"
                :title="t('covers.main_tip')"
                data-test="make-main"
                @click="makeMain(c)"
              >
                {{ t('covers.make_main') }}
              </button>
              <button
                v-if="!c.active && st.allows('POST /v1/library/mangas/{id}/covers/use')"
                type="button"
                class="opens btn btn-sm btn-outline-primary py-0"
                :title="t('covers.use_title', { title })"
                data-test="use-cover"
                @click="use(c)"
              >
                {{ t('covers.use') }}
              </button>
              <span class="ms-auto d-flex gap-1">
                <button
                  v-if="canSetVolume && c.source !== 'page'"
                  type="button"
                  class="btn btn-sm btn-outline-secondary py-0"
                  :title="t('covers.volume_tip')"
                  :aria-label="t('covers.volume_tip')"
                  data-test="cover-settings"
                  @click="openTags([c])"
                >
                  <i class="bi bi-gear" />
                </button>
                <button
                  v-if="!c.active && canDelete"
                  type="button"
                  class="btn btn-sm btn-outline-danger py-0"
                  :title="t('covers.delete')"
                  :aria-label="t('covers.delete')"
                  data-test="delete-cover"
                  @click="remove([c])"
                >
                  <i class="bi bi-trash" />
                </button>
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* every button of a card on one line */
.cover-actions .btn {
  --bs-btn-padding-x: 0.4rem;
  --bs-btn-font-size: 0.8125rem;
}
</style>

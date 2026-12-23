<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive, ref, watch } from 'vue'
import client, { fetchJSON, ok } from '@/api/client'
import { change } from '@/api/changes'
import { coverFileURL } from '@/api/urls'
import type { CoverFetch, CoverList, LibraryCover } from '@/api/schemas'
import AddCoversDialog from '@/components/AddCoversDialog.vue'
import CoverImg from '@/components/CoverImg.vue'
import FilterBox from '@/components/FilterBox.vue'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import ProviderName from '@/components/ProviderName.vue'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import SelectBox from '@/components/SelectBox.vue'
import SelectionBar from '@/components/SelectionBar.vue'
import TickList from '@/components/TickList.vue'
import TimeText from '@/components/TimeText.vue'
import ViewSwitch from '@/components/ViewSwitch.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useSelection } from '@/composables/useSelection'
import { byQuality, num, size, sourceNames } from '@/composables/format'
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
const covers = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/covers', path.value)),
  [() => props.manga]
)

// sorted by volume, the same volume's covers are side by side, the best first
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
    return list.sort((a, b) => (a.volume ?? 0) - (b.volume ?? 0) || byQuality(a, b))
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

// the volume, language and type of the covers in tagging. One: its own, to edit. Several:
// a field left empty stays as each has it, unless it's ticked to be cleared
const tagging = ref<LibraryCover[]>()
const bulk = computed(() => (tagging.value?.length ?? 0) > 1)
const tags = reactive({ volume: '' as number | '', locale: '', kind: '' })
const clear = reactive({ volume: false, locale: false, kind: false })
function openTags(list: LibraryCover[]) {
  const c = list.length === 1 ? list[0] : undefined
  Object.assign(tags, { volume: c?.volume ?? '', locale: c?.locale ?? '', kind: c?.kind ?? '' })
  Object.assign(clear, { volume: false, locale: false, kind: false })
  tagging.value = list
}
function tagsBody() {
  const list = tagging.value!
  if (!bulk.value) {
    const c = list[0]!
    const volume = Number(tags.volume) || 0
    // a volume left as it was isn't marked as set by hand
    return {
      cover: c.id,
      volume: volume === (c.volume ?? 0) ? undefined : volume,
      locale: tags.locale,
      kind: tags.kind
    }
  }
  return {
    covers: list.map((c) => c.id),
    volume: clear.volume ? 0 : tags.volume === '' ? undefined : Number(tags.volume),
    locale: clear.locale ? '' : tags.locale || undefined,
    kind: clear.kind ? '' : tags.kind || undefined
  }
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
// a cover of the manga, not of a volume (or a page put in a chapter)
const whole = (c: LibraryCover) => !c.volume && c.source !== 'page'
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
      data-test="cover-volume-dialog"
      @close="tagging = undefined"
      @submit="saveTags"
    >
      <label class="form-label small mb-1" for="cover-volume">{{ t('covers.volume_field') }}</label>
      <div class="d-flex align-items-center gap-2 mb-2">
        <input
          id="cover-volume"
          v-model="tags.volume"
          type="number"
          min="0"
          step="any"
          class="form-control form-control-sm"
          :disabled="bulk && clear.volume"
          :placeholder="bulk ? t('covers.left_as_is') : undefined"
          data-test="cover-volume-number"
        />
        <label v-if="bulk" class="form-check small text-nowrap mb-0">
          <input
            v-model="clear.volume"
            type="checkbox"
            class="form-check-input"
            data-test="clear-volume"
          />
          {{ t('covers.clear_volume') }}
        </label>
      </div>
      <label class="form-label small mb-1" for="cover-locale">{{
        t('covers.language_field')
      }}</label>
      <div class="d-flex align-items-center gap-2 mb-2">
        <input
          id="cover-locale"
          v-model.trim="tags.locale"
          list="cover-locales"
          autocomplete="off"
          class="form-control form-control-sm"
          :disabled="bulk && clear.locale"
          :placeholder="bulk ? t('covers.left_as_is') : undefined"
          data-test="cover-locale"
        />
        <label v-if="bulk" class="form-check small text-nowrap mb-0">
          <input
            v-model="clear.locale"
            type="checkbox"
            class="form-check-input"
            data-test="clear-locale"
          />
          {{ t('covers.clear_tag') }}
        </label>
      </div>
      <datalist id="cover-locales">
        <option v-for="l in covers.data.value?.locales" :key="l" :value="l" />
      </datalist>
      <label class="form-label small mb-1" for="cover-kind">{{ t('covers.type_field') }}</label>
      <div class="d-flex align-items-center gap-2 mb-2">
        <input
          id="cover-kind"
          v-model.trim="tags.kind"
          list="cover-kinds"
          autocomplete="off"
          class="form-control form-control-sm"
          :disabled="bulk && clear.kind"
          :placeholder="bulk ? t('covers.left_as_is') : undefined"
          data-test="cover-kind"
        />
        <label v-if="bulk" class="form-check small text-nowrap mb-0">
          <input
            v-model="clear.kind"
            type="checkbox"
            class="form-check-input"
            data-test="clear-kind"
          />
          {{ t('covers.clear_tag') }}
        </label>
      </div>
      <datalist id="cover-kinds">
        <option v-for="k in covers.data.value?.kinds" :key="k" :value="k" />
      </datalist>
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
    <div class="row row-cols-3 row-cols-sm-4 row-cols-md-6 row-cols-xl-8 g-2">
      <div v-for="c in shown" :key="c.id" class="col" data-test="cover">
        <div
          class="card h-100"
          :class="{
            'border-primary': c.active,
            'border-warning-subtle': !c.active && part === 'volumes' && whole(c)
          }"
        >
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
          </div>
          <div class="card-body p-1 small">
            <div class="text-truncate" :title="c.file">
              <ProviderName v-if="!sourceName(c)" :id="c.source" /><span v-else>{{
                sourceName(c)
              }}</span>
            </div>
            <div class="text-secondary"><TimeText :at="c.added" /></div>
            <div data-test="cover-quality">
              {{ c.width ? `${c.width}×${c.height} · ` : ''
              }}<span class="text-secondary">{{ size(c.size) }}</span>
            </div>
            <component
              :is="canSetVolume ? 'button' : 'span'"
              v-if="c.source !== 'page' && (c.volume || canSetVolume)"
              :type="canSetVolume ? 'button' : undefined"
              class="badge border me-1"
              :class="[
                whole(c) ? 'bg-warning-subtle text-warning-emphasis' : 'text-bg-light',
                { opens: canSetVolume }
              ]"
              :title="canSetVolume ? t('covers.volume_tip') : undefined"
              data-test="cover-volume"
              @click="canSetVolume && openTags([c])"
              >{{
                c.volume ? t('volumes.volume', { n: num(c.volume) }) : t('covers.whole_manga')
              }}</component
            >
            <span
              v-if="c.locale"
              class="badge text-bg-light border me-1"
              :title="t('covers.language')"
              data-test="cover-language"
              >{{ c.locale }}</span
            >
            <span
              v-if="c.kind"
              class="badge text-bg-light border me-1 text-truncate mw-100"
              :title="t('covers.type')"
              data-test="cover-type"
              >{{ c.kind }}</span
            >
            <template v-if="part === 'volumes' && volumeOf(c)">
              <span
                v-if="volumeOf(c)!.cover === c.id"
                class="badge text-bg-success me-1"
                :title="t('covers.main_tip')"
                data-test="main-cover"
                >{{ t('covers.main') }}</span
              >
              <button
                v-else-if="canMain"
                type="button"
                class="btn btn-sm btn-outline-secondary py-0 me-1"
                :title="t('covers.main_tip')"
                data-test="make-main"
                @click="makeMain(c)"
              >
                {{ t('covers.make_main') }}
              </button>
            </template>
            <span v-if="c.active" class="badge text-bg-primary" data-test="active-cover">{{
              t('covers.in_use')
            }}</span>
            <button
              v-else-if="st.allows('POST /v1/library/mangas/{id}/covers/use')"
              class="opens btn btn-sm btn-outline-primary py-0"
              data-test="use-cover"
              @click="use(c)"
            >
              {{ t(part === 'volumes' ? 'covers.use_manga' : 'covers.use') }}
            </button>
            <button
              v-if="!c.active && canDelete"
              type="button"
              class="opens btn btn-sm btn-outline-danger py-0 ms-1"
              :title="t('covers.delete')"
              :aria-label="t('covers.delete')"
              data-test="delete-cover"
              @click="remove([c])"
            >
              <i class="bi bi-trash" />
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

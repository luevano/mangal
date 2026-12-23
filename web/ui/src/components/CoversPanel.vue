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
import TickList from '@/components/TickList.vue'
import TimeText from '@/components/TimeText.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { byQuality, num, size, sourceNames } from '@/composables/format'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a library manga's covers (MANGA-124): every one it had, kept in its folder's .covers/;
// "Use this" makes one its cover file (a plan, undoable), Add covers gets new ones (its
// sources' at once, or picked), Upload keeps a custom one, the precedence says which new one a fetch makes the cover
const props = defineProps<{ manga: number; title: string }>()
// active: the cover.jpg's hash, after it changed
const emit = defineEmits<{ active: [hash: string] }>()
const st = useStatus()
const plan = usePlan()
const action = useAction()
const providers = useProviders()
void providers.load()
const canSetVolume = computed(() => st.allows('PUT /v1/library/mangas/{id}/covers/volume'))
const path = computed(() => ({ params: { path: { id: props.manga } } }))
const covers = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/covers', path.value)),
  [() => props.manga]
)

// sorted by volume, the same volume's covers are side by side, the best first
const sort = ref<'newest' | 'quality' | 'volume'>('newest')
const sorted = computed(() => {
  const list = [...(covers.data.value?.covers ?? [])]
  if (sort.value === 'quality') return list.sort(byQuality)
  if (sort.value === 'volume')
    return list.sort((a, b) => (a.volume ?? 0) - (b.volume ?? 0) || byQuality(a, b))
  return list
})

// languages and types to tick, each shown only when this manga's covers differ in it
const text = ref('')
const off = reactive({ locale: [] as string[], kind: [] as string[] })
const facets = computed(() =>
  (['locale', 'kind'] as const)
    .map((key) => {
      const counts = new Map<string, number>()
      for (const c of covers.data.value?.covers ?? [])
        counts.set(c[key] ?? '', (counts.get(c[key] ?? '') ?? 0) + 1)
      const options = [...counts.keys()]
        .sort()
        .map((value) => ({ value, label: value || t('covers.unset'), count: counts.get(value) }))
      return { key, title: t(key === 'locale' ? 'covers.language' : 'covers.type'), options }
    })
    .filter((f) => f.options.length > 1)
)
const shown = computed(() => {
  if (!facets.value.length) return sorted.value
  const q = text.value.trim().toLowerCase()
  return sorted.value.filter(
    (c) =>
      facets.value.every((f) => !off[f.key].includes(c[f.key] ?? '')) &&
      `${sourceName(c) || providers.name(c.source)} ${c.locale ?? ''} ${c.kind ?? ''}`
        .toLowerCase()
        .includes(q)
  )
})
function clearFilter() {
  off.locale = []
  off.kind = []
}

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

// the volume, language and type of a cover
const tagging = ref<LibraryCover>()
const tags = reactive({ volume: '' as number | '', locale: '', kind: '' })
function openTags(c: LibraryCover) {
  Object.assign(tags, { volume: c.volume ?? '', locale: c.locale ?? '', kind: c.kind ?? '' })
  tagging.value = c
}
async function saveTags() {
  const c = tagging.value!
  const volume = Number(tags.volume) || 0
  const r = await action.run(() =>
    ok(
      client.PUT('/v1/library/mangas/{id}/covers/volume', {
        ...path.value,
        // a volume left as it was isn't marked as set by hand
        body: {
          cover: c.id,
          volume: volume === (c.volume ?? 0) ? undefined : volume,
          locale: tags.locale,
          kind: tags.kind
        }
      })
    )
  )
  if (!r) return
  tagging.value = undefined
  await covers.load()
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
      <select
        v-if="(covers.data.value?.covers.length ?? 0) > 1"
        v-model="sort"
        class="form-select form-select-sm w-auto"
        :aria-label="t('covers.sort.label')"
        :title="t('covers.sort.label')"
        data-test="cover-sort"
      >
        <option value="newest">{{ t('covers.sort.newest') }}</option>
        <option value="quality">{{ t('covers.sort.quality') }}</option>
        <option value="volume">{{ t('covers.sort.volume') }}</option>
      </select>
      <FilterBox
        v-if="facets.length"
        v-model="text"
        style="width: 20rem"
        :fields="t('covers.filter_fields')"
        :active="facets.filter((f) => off[f.key].length).length"
        @clear="clearFilter"
      >
        <div v-for="f in facets" :key="f.key" :data-test="`cover-filter-${f.key}`">
          <h6 class="dropdown-header px-0">{{ f.title }}</h6>
          <TickList :options="f.options" :off="off[f.key]" @set="(v) => (off[f.key] = v)" />
        </div>
      </FilterBox>
      <div
        v-if="covers.data.value && st.allows('PUT /v1/library/mangas/{id}/covers/precedence')"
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
      :title="t('covers.tags_title')"
      :open="!!tagging"
      :submit-text="t('plan.verb.set')"
      :busy="action.busy.value"
      data-test="cover-volume-dialog"
      @close="tagging = undefined"
      @submit="saveTags"
    >
      <label class="form-label small mb-1" for="cover-volume">{{ t('covers.volume_field') }}</label>
      <input
        id="cover-volume"
        v-model="tags.volume"
        type="number"
        min="0"
        step="any"
        class="form-control form-control-sm mb-2"
        data-test="cover-volume-number"
      />
      <label class="form-label small mb-1" for="cover-locale">{{
        t('covers.language_field')
      }}</label>
      <input
        id="cover-locale"
        v-model.trim="tags.locale"
        list="cover-locales"
        autocomplete="off"
        class="form-control form-control-sm mb-2"
        data-test="cover-locale"
      />
      <datalist id="cover-locales">
        <option v-for="l in covers.data.value?.locales" :key="l" :value="l" />
      </datalist>
      <label class="form-label small mb-1" for="cover-kind">{{ t('covers.type_field') }}</label>
      <input
        id="cover-kind"
        v-model.trim="tags.kind"
        list="cover-kinds"
        autocomplete="off"
        class="form-control form-control-sm"
        data-test="cover-kind"
      />
      <datalist id="cover-kinds">
        <option v-for="k in covers.data.value?.kinds" :key="k" :value="k" />
      </datalist>
    </FormModal>
    <LoadState
      :loading="covers.loading.value && !covers.data.value"
      :error="covers.error.value"
      :empty="covers.data.value && !covers.data.value.covers.length"
      :empty-text="t('covers.none')"
    />
    <div class="row row-cols-3 row-cols-sm-4 row-cols-md-6 row-cols-xl-8 g-2">
      <div v-for="c in shown" :key="c.id" class="col" data-test="cover">
        <div
          class="card h-100"
          :class="{ 'border-primary': c.active, 'border-warning-subtle': !c.active && whole(c) }"
        >
          <CoverImg :src="coverFileURL(manga, c.id)" size="card" />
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
              @click="canSetVolume && openTags(c)"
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
            <span v-if="c.active" class="badge text-bg-primary" data-test="active-cover">{{
              t('covers.in_use')
            }}</span>
            <button
              v-else-if="st.allows('POST /v1/library/mangas/{id}/covers/use')"
              class="opens btn btn-sm btn-outline-primary py-0"
              data-test="use-cover"
              @click="use(c)"
            >
              {{ t('covers.use') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

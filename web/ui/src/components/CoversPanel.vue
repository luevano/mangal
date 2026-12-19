<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import client, { fetchJSON, ok } from '@/api/client'
import { change } from '@/api/changes'
import { coverFileURL } from '@/api/urls'
import type { CoverList, LibraryCover } from '@/api/schemas'
import CoverImg from '@/components/CoverImg.vue'
import LoadState from '@/components/LoadState.vue'
import ProviderName from '@/components/ProviderName.vue'
import TimeText from '@/components/TimeText.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { size, sourceNames } from '@/composables/format'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a library manga's covers (MANGA-124): every one it had, kept in its folder's .covers/;
// "Use this" makes one its cover file (a plan, undoable), Fetch asks every source again,
// Upload keeps a custom one, the precedence says which new one a fetch makes the cover
const props = defineProps<{ manga: number; title: string }>()
// active: the cover.jpg's hash, after it changed
const emit = defineEmits<{ active: [hash: string] }>()
const st = useStatus()
const plan = usePlan()
const action = useAction()
const path = computed(() => ({ params: { path: { id: props.manga } } }))
const covers = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/covers', path.value)),
  [() => props.manga]
)

const precedence = ref('')
const order = ref('')
watch(covers.data, (l) => {
  const p = l?.precedence ?? ''
  precedence.value = !p || p === 'pinned' || p === 'newest' ? p : 'order'
  order.value = precedence.value === 'order' ? p : ''
})

function sourceName(c: LibraryCover): string {
  if (c.source === 'custom') return 'Uploaded'
  if (c.source === 'file') return 'Folder'
  return sourceNames[c.source] ?? ''
}

function loaded(l: CoverList) {
  covers.data.value = l
}

async function fetchCovers() {
  const r = await action.run(
    () => ok(client.POST('/v1/library/mangas/{id}/covers/fetch', path.value)),
    (r) =>
      r.added?.length
        ? `${r.added.length} new ${r.added.length === 1 ? 'cover' : 'covers'}`
        : 'No new covers'
  )
  if (!r) return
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
    'Cover uploaded'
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
    'Precedence saved'
  )
  if (r) loaded(r)
}

function use(c: LibraryCover) {
  plan.open({
    title: `Use this cover for ${props.title}`,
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
        v-if="st.allows('POST /v1/library/mangas/{id}/covers/fetch')"
        class="btn btn-sm btn-outline-secondary"
        data-test="fetch-covers"
        title="Get the cover of each of its providers and metadata sites and keep the new ones"
        :disabled="action.busy.value"
        @click="fetchCovers"
      >
        <i class="bi bi-arrow-repeat me-1" />Fetch covers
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
          title="Keep an image of yours as a cover (JPEG, PNG, GIF or WebP, 20 MB at most)"
          :disabled="action.busy.value"
          @click="fileInput?.click()"
        >
          <i class="bi bi-upload me-1" />Upload
        </button>
      </template>
      <div
        v-if="covers.data.value && st.allows('PUT /v1/library/mangas/{id}/covers/precedence')"
        class="d-flex align-items-center gap-1 ms-auto small"
      >
        <label
          for="cover-precedence"
          class="text-secondary"
          title="Which new cover a fetch (a download, Refresh data, Rewrite metadata) makes the cover file"
          >New covers:</label
        >
        <select
          id="cover-precedence"
          v-model="precedence"
          class="form-select form-select-sm w-auto"
          data-test="cover-precedence"
          @change="precedence !== 'order' && savePrecedence()"
        >
          <option value="">Default ({{ covers.data.value.default }})</option>
          <option value="pinned">Keep the cover</option>
          <option value="newest">Use the newest</option>
          <option value="order">Source order</option>
        </select>
        <template v-if="precedence === 'order'">
          <input
            v-model.trim="order"
            class="form-control form-control-sm w-auto"
            placeholder="provider, anilist"
            title="Comma separated: provider ids, metadata sites (anilist, …), provider (any of its providers), custom"
            @keyup.enter="savePrecedence"
          />
          <button
            class="btn btn-sm btn-outline-primary"
            :disabled="action.busy.value || !order"
            @click="savePrecedence"
          >
            Save
          </button>
        </template>
      </div>
    </div>
    <LoadState
      :loading="covers.loading.value && !covers.data.value"
      :error="covers.error.value"
      :empty="covers.data.value && !covers.data.value.covers.length"
      empty-text="No covers kept yet: Fetch covers gets them."
    />
    <div class="row row-cols-3 row-cols-sm-4 row-cols-md-6 row-cols-xl-8 g-2">
      <div v-for="c in covers.data.value?.covers ?? []" :key="c.id" class="col" data-test="cover">
        <div class="card h-100" :class="{ 'border-primary': c.active }">
          <CoverImg :src="coverFileURL(manga, c.id)" size="card" />
          <div class="card-body p-1 small">
            <div class="text-truncate" :title="c.file">
              <ProviderName v-if="!sourceName(c)" :id="c.source" /><span v-else>{{
                sourceName(c)
              }}</span>
            </div>
            <div class="text-secondary"><TimeText :at="c.added" /></div>
            <div class="text-secondary">
              {{ c.width ? `${c.width}×${c.height} · ` : '' }}{{ size(c.size) }}
            </div>
            <span v-if="c.active" class="badge text-bg-primary" data-test="active-cover"
              >In use</span
            >
            <button
              v-else-if="st.allows('POST /v1/library/mangas/{id}/covers/use')"
              class="opens btn btn-sm btn-outline-primary py-0"
              data-test="use-cover"
              @click="use(c)"
            >
              Use this
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

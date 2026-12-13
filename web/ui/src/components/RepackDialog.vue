<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { libraryPageURL } from '@/api/urls'
import FormModal from '@/components/FormModal.vue'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'
import { usePlan } from '@/stores/plan'

// repacks chapters into new versions (MANGA-102): pages removed (one chapter: picked in
// its page grid), spreads split, WebP; the plan dialog says what happens and starts the job
const props = defineProps<{ open: boolean; manga: number; title: string; paths: string[]; label: string }>()
const emit = defineEmits<{ close: [] }>()
const st = useStatus()

const form = reactive({ split: false, direction: '', webp: false, quality: 90, active: true })
const removed = ref(new Set<number>())
const single = computed(() => (props.paths.length === 1 ? props.paths[0] : undefined))

// "make it the active one" is remembered per user (GET/PUT /v1/me/ui/repack.active)
const pref = { params: { path: { key: 'repack.active' } } }
watch(
  () => props.open,
  (open) => {
    if (!open) return
    removed.value = new Set()
    ok(client.GET('/v1/me/ui/{key}', pref))
      .then((r) => (form.active = r.value !== false))
      .catch(() => {})
  },
  { immediate: true }
)
function setActive(v: boolean) {
  form.active = v
  client.PUT('/v1/me/ui/{key}', { ...pref, body: { value: v ? null : false } }).catch(() => {})
}

// the one chapter's pages, for the grid
const pages = useLoad(
  () => (props.open && single.value ? ok(client.GET('/v1/library/mangas/{id}/pages', { params: { path: { id: props.manga }, query: { path: single.value } } })) : Promise.resolve(undefined)),
  [() => props.open, () => single.value]
)
function toggle(n: number) {
  const s = new Set(removed.value)
  if (s.has(n)) s.delete(n)
  else s.add(n)
  removed.value = s
}

// whether the replaced files are kept: the manga's setting, else the server's
const versions = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: props.manga } } })) : Promise.resolve(undefined)),
  [() => props.open]
)
const canManage = computed(() => st.allows('PUT /v1/library/mangas/{id}/versions/keep-original'))
const keepOwn = computed(() => versions.data.value?.keep_original ?? '')
const keeps = computed(() => (keepOwn.value ? keepOwn.value === 'on' : !!versions.data.value?.keep_original_default))
async function setKeep(v: string) {
  versions.data.value = await ok(client.PUT('/v1/library/mangas/{id}/versions/keep-original', { params: { path: { id: props.manga } }, body: { keep: v } }))
}

const nothing = computed(() => !form.split && !form.webp && !removed.value.size)
const outcome = computed(() => {
  if (!form.active) return 'The new versions go next to the chapters, which stay as they are: switch with "Use this" under a chapter.'
  if (keeps.value) return 'The new versions replace the chapters; the ones they replace are kept next to them, as versions.'
  return 'The new versions replace the chapters; the ones they replace go to the trash (undo or the trash bring them back, until it is emptied).'
})

function submit() {
  const body = {
    chapters: props.paths.map((path) => ({ path, ...(single.value && removed.value.size ? { remove: [...removed.value].sort((a, b) => a - b) } : {}) })),
    split: form.split || undefined,
    direction: form.split && form.direction ? form.direction : undefined,
    webp: form.webp || undefined,
    quality: form.webp && form.quality !== 90 ? form.quality : undefined,
    inactive: !form.active || undefined
  }
  emit('close')
  usePlan().open({ title: `Repack ${props.label} of ${props.title}`, verb: 'Repack', run: change('POST', `/library/mangas/${props.manga}/repack`, body) })
}
</script>

<template>
  <FormModal :title="`Repack ${label}`" :open="open" submit-text="Plan" :disabled="nothing" size="xl" data-test="repack-dialog" @close="emit('close')" @submit="submit">
    <p class="small text-secondary">Each chapter is written again as a new CBZ version, without upscaling. Nothing is lost: undo brings everything back.</p>
    <template v-if="single">
      <label class="form-label small mb-1">Pages to remove <span class="text-secondary">(click to pick)</span></label>
      <div v-if="pages.data.value?.pdf" class="small text-secondary mb-2">A PDF has no pages to repack.</div>
      <div v-else class="page-grid mb-3">
        <button
          v-for="p in pages.data.value?.pages ?? []"
          :key="p.index"
          type="button"
          class="page btn p-0"
          :class="{ removed: removed.has(p.index + 1) }"
          :title="`Page ${p.index + 1}${removed.has(p.index + 1) ? ' (removed)' : ''}`"
          data-test="repack-page"
          @click="toggle(p.index + 1)"
        >
          <img :src="libraryPageURL(manga, single, p.index)" loading="lazy" :alt="`page ${p.index + 1}`" />
          <span class="num">{{ p.index + 1 }}</span>
        </button>
      </div>
    </template>
    <div class="form-check mb-1">
      <input id="rp-split" v-model="form.split" class="form-check-input" type="checkbox" data-test="repack-split" />
      <label class="form-check-label" for="rp-split">Split double pages (pages wider than tall) in two</label>
    </div>
    <div v-if="form.split" class="ms-4 mb-2">
      <select v-model="form.direction" class="form-select form-select-sm w-auto" data-test="repack-direction">
        <option value="">Reading direction: the chapter's (right to left when it doesn't say)</option>
        <option value="rtl">Right to left (manga): the right half first</option>
        <option value="ltr">Left to right: the left half first</option>
      </select>
    </div>
    <div class="form-check mb-1">
      <input id="rp-webp" v-model="form.webp" class="form-check-input" type="checkbox" data-test="repack-webp" />
      <label class="form-check-label" for="rp-webp">Re-encode the pages as WebP (a page stays as it is when WebP isn't smaller)</label>
    </div>
    <div v-if="form.webp" class="ms-4 mb-2 d-flex align-items-center gap-2 small">
      <label for="rp-q">Quality</label>
      <input id="rp-q" v-model.number="form.quality" type="number" min="1" max="100" class="form-control form-control-sm w-auto" />
    </div>
    <hr />
    <div class="form-check mb-1">
      <input id="rp-active" :checked="form.active" class="form-check-input" type="checkbox" data-test="repack-active" @change="setActive(($event.target as HTMLInputElement).checked)" />
      <label class="form-check-label" for="rp-active">Make it the active one</label>
    </div>
    <div v-if="form.active" class="ms-4 mb-2 small">
      <label class="me-2" for="rp-keep">Keep the unprocessed original</label>
      <select id="rp-keep" :value="keepOwn" class="form-select form-select-sm d-inline-block w-auto" :disabled="!canManage" data-test="repack-keep" @change="setKeep(($event.target as HTMLSelectElement).value)">
        <option value="">server default ({{ versions.data.value?.keep_original_default ? 'keep' : "don't keep" }})</option>
        <option value="on">keep, for this manga</option>
        <option value="off">don't keep, for this manga</option>
      </select>
      <div v-if="keeps" class="text-warning mt-1" data-test="repack-disk-warning"><i class="bi bi-exclamation-triangle" /> Keeping originals takes the disk space of both versions.</div>
    </div>
    <p class="small mb-0" data-test="repack-outcome">{{ outcome }}</p>
  </FormModal>
</template>

<style scoped>
.page-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(90px, 1fr));
  gap: 0.5rem;
  max-height: 45vh;
  overflow-y: auto;
}
.page {
  position: relative;
  border: 2px solid transparent;
}
.page img {
  width: 100%;
  aspect-ratio: 2 / 3;
  object-fit: contain;
  background: var(--bs-tertiary-bg);
}
.page.removed {
  border-color: var(--bs-danger);
}
.page.removed img {
  opacity: 0.3;
}
.page .num {
  position: absolute;
  bottom: 2px;
  right: 4px;
  font-size: 0.75rem;
  background: var(--bs-body-bg);
  padding: 0 0.25rem;
}
</style>

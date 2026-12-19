<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { libraryPageURL } from '@/api/urls'
import FormModal from '@/components/FormModal.vue'
import HelpText from '@/components/HelpText.vue'
import InfoTip from '@/components/InfoTip.vue'
import PreviewDialog from '@/components/PreviewDialog.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'
import { usePlan } from '@/stores/plan'
import { mangaProfileName, missingUpscaler, requestOf, resolve, useMemoryEstimate, type ProcessingChoice } from '@/composables/processing'
import { useProfiles } from '@/stores/profiles'

// repacks chapters into new versions (MANGA-102): pages removed (one chapter: picked in
// its page grid), upscaled, spreads split, WebP; the plan dialog says what happens and
// starts the job (queued: its id, for a compare once it's done). version: one chapter's
// version to repack (a version row's), else the chapters' active ones. One chapter held in
// memory can be previewed first (ui-decisions.md "Preview before keeping"): the job makes
// it, the compare shows it with Keep / Discard.
const props = defineProps<{ open: boolean; manga: number; title: string; paths: string[]; label: string; version?: number }>()
const emit = defineEmits<{ close: []; queued: [job: number, paths: string[]] }>()
const st = useStatus()

const form = reactive({ active: true, preview: true })
// the preview being made or shown (its id)
const previewing = ref<string>()
// its steps: custom (none yet) when it opens, the manga's, the default, a profile
const choice = ref<ProcessingChoice>({ pick: 'custom', custom: {} })
const removed = ref(new Set<number>())
const single = computed(() => (props.paths.length === 1 ? props.paths[0] : undefined))

// "make it the active one" is remembered per user (GET/PUT /v1/me/ui/repack.active)
const pref = { params: { path: { key: 'repack.active' } } }
watch(
  () => props.open,
  (open) => {
    if (!open) return
    removed.value = new Set()
    choice.value = { pick: 'custom', custom: {} }
    form.preview = true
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
  () => (props.open && single.value ? ok(client.GET('/v1/library/mangas/{id}/pages', { params: { path: { id: props.manga }, query: { path: single.value, version: props.version } } })) : Promise.resolve(undefined)),
  [() => props.open, () => single.value, () => props.version]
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

const info = useLoad(() => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)), [() => props.open])
const profiles = useProfiles()
const sources = computed(() => ({ manga: versions.data.value?.effective, default: info.data.value?.default, profiles: profiles.list }))
const steps = computed(() => requestOf(choice.value, sources.value))
// the server's estimate of the steps for these chapters: the picker's note, and whether a
// preview (held in memory) can be made
const memory = useMemoryEstimate(
  () => (props.open ? props.manga : undefined),
  () => props.paths,
  () => steps.value
)
const noPreview = computed(() => {
  if (!single.value) return 'One chapter at a time: pick one to preview it.'
  if (memory.value?.blocked) return `It can't run: ${memory.value.blocked}.`
  if (memory.value?.stream) return 'Too big to hold in memory: it is written page by page, so there is no preview (download.process.memory_limit).'
  return ''
})
// an upscaler not set up: the picker links to its setting, no plan
const blocked = computed(() => !!missingUpscaler(resolve(choice.value, sources.value), info.data.value?.upscalers))
const nothing = computed(() => (!steps.value && !removed.value.size) || blocked.value)
const outcome = computed(() => {
  if (!form.active) return 'The new versions go next to the chapters, which stay as they are: switch with "Use this" under a chapter.'
  if (keeps.value) return 'The new versions replace the chapters; the ones they replace are kept next to them, as versions.'
  return 'The new versions replace the chapters; the ones they replace go to the trash (undo or the trash bring them back, until it is emptied).'
})

function submit() {
  const body = {
    chapters: props.paths.map((path) => ({
      path,
      ...(single.value && removed.value.size ? { remove: [...removed.value].sort((a, b) => a - b) } : {}),
      ...(single.value && props.version ? { version: props.version } : {})
    })),
    ...steps.value,
    inactive: !form.active || undefined,
    preview: (form.preview && !noPreview.value) || undefined
  }
  const paths = [...props.paths]
  emit('close')
  usePlan().open({
    title: `Repack ${props.label} of ${props.title}`,
    verb: body.preview ? 'Make the preview' : 'Repack',
    run: change('POST', `/library/mangas/${props.manga}/repack`, body),
    onApplied: (res) => {
      if (res.preview) {
        usePlan().close()
        previewing.value = res.preview
      } else if (res.job) emit('queued', res.job.id, paths)
    }
  })
}
</script>

<template>
  <FormModal :title="`Repack ${label}`" :open="open" submit-text="Plan" :disabled="nothing" size="xl" data-test="repack-dialog" @close="emit('close')" @submit="submit">
    <HelpText class="mt-0 mb-2">Each chapter becomes a new version. Undo brings everything back.</HelpText>
    <template v-if="single">
      <label class="form-label small mb-1">Pages to remove <InfoTip text="Click a page to pick it" /></label>
      <HelpText v-if="pages.data.value?.pdf" class="mb-2">A PDF has no pages to repack.</HelpText>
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
          <img :src="libraryPageURL(manga, single, p.index, version, pages.data.value?.key)" loading="lazy" :alt="`page ${p.index + 1}`" />
          <span class="num">{{ p.index + 1 }}</span>
        </button>
      </div>
    </template>
    <label class="form-label small mb-1" for="rp-pick">Processing</label>
    <ProcessingPicker v-model="choice" :info="info.data.value" :manga="versions.data.value?.effective" :manga-profile="mangaProfileName(versions.data.value)" :memory="memory" id-prefix="rp" />
    <hr />
    <div class="form-check mb-1">
      <input id="rp-active" :checked="form.active" class="form-check-input" type="checkbox" data-test="repack-active" @change="setActive(($event.target as HTMLInputElement).checked)" />
      <label class="form-check-label" for="rp-active">Make it the active one</label>
    </div>
    <div v-if="form.active" class="ms-4 mb-2 small">
      <label class="me-2" for="rp-keep">Keep the original</label>
      <select id="rp-keep" :value="keepOwn" class="form-select form-select-sm d-inline-block w-auto" :disabled="!canManage" data-test="repack-keep" @change="setKeep(($event.target as HTMLSelectElement).value)">
        <option value="">Server default ({{ versions.data.value?.keep_original_default ? 'keep' : "don't keep" }})</option>
        <option value="on">Keep</option>
        <option value="off">Don't keep</option>
      </select>
      <div v-if="keeps" class="text-warning mt-1" data-test="repack-disk-warning"><i class="bi bi-exclamation-triangle" /> Takes the disk space of both versions.</div>
    </div>
    <p class="small mb-0" data-test="repack-outcome">{{ outcome }}</p>
    <div class="form-check mt-2 mb-0">
      <input id="rp-preview" v-model="form.preview" class="form-check-input" type="checkbox" :disabled="!!noPreview" data-test="repack-preview" />
      <label class="form-check-label" for="rp-preview">Preview first</label>
      <InfoTip v-if="noPreview" :text="noPreview" data-test="repack-no-preview" />
    </div>
    <HelpText v-if="!noPreview && form.preview" class="mt-0 ms-4">Made in memory and shown next to the chapter: keep it or discard it. Nothing is written before.</HelpText>
  </FormModal>
  <PreviewDialog v-if="previewing" :id="previewing" :manga="manga" :title="title" :version="version" @close="previewing = undefined" />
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

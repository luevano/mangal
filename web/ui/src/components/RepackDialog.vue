<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { libraryPageURL } from '@/api/urls'
import FormModal from '@/components/FormModal.vue'
import HelpText from '@/components/HelpText.vue'
import InfoTip from '@/components/InfoTip.vue'
import SettingLink from '@/components/SettingLink.vue'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'
import { usePlan } from '@/stores/plan'
import { pdfHelp, realesrganModels, repackFormatLabel, repackFormats, upscalerNames, upscalerScales } from '@/composables/versions'

// repacks chapters into new versions (MANGA-102): pages removed (one chapter: picked in
// its page grid), upscaled, spreads split, WebP; the plan dialog says what happens and
// starts the job (queued: its id, for a compare once it's done)
const props = defineProps<{ open: boolean; manga: number; title: string; paths: string[]; label: string }>()
const emit = defineEmits<{ close: []; queued: [job: number, paths: string[]] }>()
const st = useStatus()

const form = reactive({ split: false, splitMode: '', format: 'CBZ', direction: '', webp: false, quality: 90, active: true, upscale: '', scale: 2, noise: 0, model: 'realesr-animevideov3' })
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

// the upscalers set up on the server (tools.* in its mangal.toml); the others are offered disabled
const upscalers = computed(() => versions.data.value?.upscalers ?? [])
const scales = computed(() => upscalerScales(form.upscale, form.model))
watch(scales, (list) => {
  if (list.length && !list.includes(form.scale)) form.scale = list.includes(2) ? 2 : list[0]!
})

const nothing = computed(() => !form.split && !form.webp && !form.upscale && form.format === 'CBZ' && !removed.value.size)
const outcome = computed(() => {
  if (!form.active) return 'The new versions go next to the chapters, which stay as they are: switch with "Use this" under a chapter.'
  if (keeps.value) return 'The new versions replace the chapters; the ones they replace are kept next to them, as versions.'
  return 'The new versions replace the chapters; the ones they replace go to the trash (undo or the trash bring them back, until it is emptied).'
})

function submit() {
  const body = {
    chapters: props.paths.map((path) => ({ path, ...(single.value && removed.value.size ? { remove: [...removed.value].sort((a, b) => a - b) } : {}) })),
    split: form.split || undefined,
    split_mode: form.split && form.splitMode ? form.splitMode : undefined,
    direction: form.split && form.direction ? form.direction : undefined,
    webp: form.webp || undefined,
    quality: form.webp && form.quality !== 90 ? form.quality : undefined,
    format: form.format !== 'CBZ' ? form.format : undefined,
    upscale: form.upscale
      ? { tool: form.upscale, scale: form.scale, ...(form.upscale === 'waifu2x' ? { noise: form.noise || undefined } : { model: form.model }) }
      : undefined,
    inactive: !form.active || undefined
  }
  const paths = [...props.paths]
  emit('close')
  usePlan().open({
    title: `Repack ${props.label} of ${props.title}`,
    verb: 'Repack',
    run: change('POST', `/library/mangas/${props.manga}/repack`, body),
    onApplied: (res) => {
      if (res.job) emit('queued', res.job.id, paths)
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
          <img :src="libraryPageURL(manga, single, p.index)" loading="lazy" :alt="`page ${p.index + 1}`" />
          <span class="num">{{ p.index + 1 }}</span>
        </button>
      </div>
    </template>
    <div class="mb-2 d-flex align-items-center gap-2 small flex-wrap">
      <label for="rp-upscale">Upscale</label>
      <select id="rp-upscale" v-model="form.upscale" class="form-select form-select-sm w-auto" data-test="repack-upscale">
        <option value="">no</option>
        <option v-for="u in upscalers" :key="u.tool" :value="u.tool" :disabled="!u.ready">
          {{ upscalerNames[u.tool] ?? u.tool }}{{ u.ready ? '' : ' (not set up)' }}
        </option>
      </select>
      <template v-if="form.upscale">
        <select v-if="form.upscale === 'realesrgan'" v-model="form.model" class="form-select form-select-sm w-auto" title="Model" data-test="repack-model">
          <option v-for="m in realesrganModels" :key="m" :value="m">{{ m }}</option>
        </select>
        <select v-model.number="form.scale" class="form-select form-select-sm w-auto" title="Scale" data-test="repack-scale">
          <option v-for="n in scales" :key="n" :value="n">{{ n }}×</option>
        </select>
        <select v-if="form.upscale === 'waifu2x'" v-model.number="form.noise" class="form-select form-select-sm w-auto" title="Denoise level" data-test="repack-noise">
          <option :value="-1">no denoise</option>
          <option v-for="n in [0, 1, 2, 3]" :key="n" :value="n">denoise {{ n }}</option>
        </select>
      </template>
    </div>
    <div v-if="upscalers.some((u) => !u.ready)" class="d-flex flex-wrap gap-2 align-items-center mb-2" data-test="upscaler-setup">
      <template v-for="u in upscalers.filter((u) => !u.ready)" :key="u.tool">
        <SettingLink v-if="st.allows('PUT /v1/config/{key}')" :setting="u.key">Set up {{ upscalerNames[u.tool] ?? u.tool }}</SettingLink>
        <HelpText v-else class="mt-0">{{ upscalerNames[u.tool] ?? u.tool }}: ask an admin to set {{ u.key }} (mangal.toml)</HelpText>
        <InfoTip v-if="u.error" :text="u.error" data-test="repack-upscaler-error" />
      </template>
    </div>
    <HelpText v-if="form.upscale" class="mt-0 mb-2">Pages come out as PNG: add WebP to keep files small. Slow without a GPU.</HelpText>
    <div class="form-check mb-1">
      <input id="rp-split" v-model="form.split" class="form-check-input" type="checkbox" data-test="repack-split" />
      <label class="form-check-label" for="rp-split">Split double pages</label>
      <HelpText class="mt-0">Pages wider than tall. Webtoon strips never.</HelpText>
    </div>
    <div v-if="form.split" class="ms-4 mb-2 d-flex flex-column gap-1 align-items-start">
      <select v-model="form.splitMode" class="form-select form-select-sm w-auto" data-test="repack-split-mode">
        <option value="">In the middle</option>
        <option value="fold">At the fold</option>
      </select>
      <select v-model="form.direction" class="form-select form-select-sm w-auto" data-test="repack-direction">
        <option value="">The chapter's direction</option>
        <option value="rtl">Right to left</option>
        <option value="ltr">Left to right</option>
      </select>
      <HelpText class="mt-0">Without a direction in the chapter: right to left.</HelpText>
    </div>
    <div class="form-check mb-1">
      <input id="rp-webp" v-model="form.webp" class="form-check-input" type="checkbox" data-test="repack-webp" />
      <label class="form-check-label" for="rp-webp">Re-encode as WebP</label>
      <InfoTip text="A page stays as it is when WebP isn't smaller" />
    </div>
    <div v-if="form.webp" class="ms-4 mb-2 d-flex align-items-center gap-2 small">
      <label for="rp-q">Quality</label>
      <input id="rp-q" v-model.number="form.quality" type="number" min="1" max="100" class="form-control form-control-sm w-auto" />
    </div>
    <div class="mb-2 d-flex align-items-center gap-2 small">
      <label for="rp-format">Format</label>
      <select id="rp-format" v-model="form.format" class="form-select form-select-sm w-auto" data-test="repack-format">
        <option v-for="f in repackFormats" :key="f" :value="f">{{ repackFormatLabel(f) }}</option>
      </select>
    </div>
    <HelpText v-if="form.format === 'PDF'" class="mt-0 mb-2" data-test="repack-pdf-help">{{ pdfHelp }}</HelpText>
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

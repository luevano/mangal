<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { errorMessage } from '@/api/errors'
import type { Processing } from '@/api/schemas'
import ModalShell from '@/components/ModalShell.vue'
import ProcessingFields from '@/components/ProcessingFields.vue'
import { useLoad } from '@/composables/useLoad'
import { processingSteps } from '@/composables/versions'
import { usePlan } from '@/stores/plan'

// a library manga's processing of new chapter downloads (MANGA-102, MANGA-52) and its
// "keep the unprocessed original"; once saved it offers to repack the chapters already
// there with the new steps (a choice, never by itself)
const props = defineProps<{ open: boolean; manga: number; title: string; paths: string[] }>()
const emit = defineEmits<{ close: [] }>()

const info = useLoad(() => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)), [() => props.open])
const versions = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: props.manga } } })) : Promise.resolve(undefined)),
  [() => props.open]
)
const processing = ref<Processing | null>(null)
const keep = ref('')
const saved = ref(false)
const error = ref('')
watch(
  () => versions.data.value,
  (v) => {
    processing.value = v?.processing ?? null
    keep.value = v?.keep_original ?? ''
  }
)
watch(
  () => props.open,
  () => {
    saved.value = false
    error.value = ''
  }
)
const keeps = computed(() => (keep.value ? keep.value === 'on' : !!versions.data.value?.keep_original_default))
// what new chapters get now: its own steps, else the server's
const effective = computed(() => processing.value ?? info.data.value?.default ?? {})
const hasSteps = computed(() => processingSteps(effective.value) !== 'nothing')

async function save() {
  error.value = ''
  try {
    const id = { params: { path: { id: props.manga } } }
    await ok(client.PUT('/v1/library/mangas/{id}/versions/processing', { ...id, body: processing.value ? { processing: processing.value } : {} }))
    if (keep.value !== (versions.data.value?.keep_original ?? '')) await ok(client.PUT('/v1/library/mangas/{id}/versions/keep-original', { ...id, body: { keep: keep.value } }))
    if (!hasSteps.value || !props.paths.length) emit('close')
    else saved.value = true
  } catch (e) {
    error.value = errorMessage(e)
  }
}
function repack() {
  const p = effective.value
  const body = { chapters: props.paths.map((path) => ({ path })), split: p.split, split_mode: p.split_mode, direction: p.direction, format: p.format, upscale: p.upscale, webp: p.webp, quality: p.quality }
  emit('close')
  usePlan().open({ title: `Repack the chapters of ${props.title}`, verb: 'Repack', run: change('POST', `/library/mangas/${props.manga}/repack`, body) })
}
</script>

<template>
  <ModalShell :title="`Processing of ${title}`" :open="open" size="lg" form data-test="processing-dialog" @close="emit('close')" @submit="save">
    <template v-if="!saved">
      <p class="small text-secondary">What happens to each new chapter downloaded for this manga, after the download. The server's default is in the Config page (download.process.*).</p>
      <ProcessingFields v-model="processing" :info="info.data.value" id-prefix="pd" />
      <hr />
      <label class="small me-2" for="pd-keep">Keep the unprocessed original</label>
      <select id="pd-keep" v-model="keep" class="form-select form-select-sm d-inline-block w-auto" data-test="processing-keep">
        <option value="">server default ({{ versions.data.value?.keep_original_default ? 'keep' : "don't keep" }})</option>
        <option value="on">keep, for this manga</option>
        <option value="off">don't keep, for this manga</option>
      </select>
      <div v-if="keeps" class="small text-warning mt-1" data-test="processing-disk-warning"><i class="bi bi-exclamation-triangle" /> Keeping originals takes the disk space of both versions.</div>
      <div v-else class="small text-secondary mt-1">The downloaded file goes to the trash once processed (undo or the trash bring it back).</div>
      <div v-if="error" class="text-danger small mt-2">{{ error }}</div>
    </template>
    <template v-else>
      <p data-test="processing-offer">
        Saved. The {{ paths.length }} chapters already here stay as they are: repack them with these steps ({{ processingSteps(effective) }})?
      </p>
      <div class="d-flex gap-2">
        <button type="button" class="btn btn-primary btn-sm opens" data-test="processing-repack" @click="repack">Repack them</button>
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="emit('close')">Not now</button>
      </div>
    </template>
    <template v-if="!saved" #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn btn-primary" data-test="form-submit">Save</button>
    </template>
  </ModalShell>
</template>

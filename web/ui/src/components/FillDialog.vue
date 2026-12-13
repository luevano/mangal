<script setup lang="ts">
import { reactive } from 'vue'
import client, { ok } from '@/api/client'
import type { ChangeResponse, FillRequest } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

// gets a provider manga's unavailable chapters from another provider: pick where from, then
// the plan dialog shows what it gets and starts the job
const props = defineProps<{ open: boolean; provider: string; mangaId: string; title: string }>()
const emit = defineEmits<{ close: [] }>()

const providers = useProviders()
const form = reactive({ from: '', from_manga_id: '', chapters: '' })

function body(): FillRequest {
  const b: FillRequest = { manga_id: props.mangaId, from: form.from }
  if (form.from_manga_id) b.from_manga_id = form.from_manga_id
  if (form.chapters) b.chapters = form.chapters
  return b
}

// the fill's plan as the plan dialog's (it has no hash: the job checks again when it runs)
async function run(apply: boolean): Promise<ChangeResponse> {
  const r = await ok(client.POST('/v1/providers/{provider}/fill', { params: { path: { provider: props.provider }, query: apply ? { apply: true } : {} }, body: body() }))
  const from = `${providers.name(r.from ?? form.from)}${r.from_manga_title ? ` "${r.from_manga_title}"` : ''}`
  return {
    applied: apply,
    plan: { kind: 'fill', hash: '', summary: `${r.found.length} chapters from ${from}`, lines: r.lines, warnings: r.warnings, nothing: !r.found.length, detail: r },
    result: apply ? { kind: 'fill', summary: r.job ? `Queued: ${r.job.title}` : 'Nothing to get.' } : undefined
  }
}

function submit() {
  emit('close')
  usePlan().open({ title: `Get the unavailable chapters of ${props.title}`, verb: 'Get them', run })
}
</script>

<template>
  <FormModal
    title="Get unavailable chapters from another provider"
    :open="open"
    submit-text="Plan"
    :disabled="!form.from"
    size="lg"
    @close="emit('close')"
    @submit="submit"
  >
      <p class="small text-secondary">The chapters of {{ title }} that can't be downloaded here, from another provider's manga (matched by number): they go into this manga's folder with its titles, recorded as the other provider's.</p>
      <MultiSearch storage-key="mangal.fill.providers" :query="title" :exclude="provider" :picked="`${form.from}/${form.from_manga_id}`" @pick="(p, m) => Object.assign(form, { from: p, from_manga_id: m.id })" />
      <label class="form-label small mb-0">Provider</label>
      <select v-model="form.from" class="form-select form-select-sm mb-2" data-test="fill-from">
        <option v-for="p in providers.enabled.filter((p) => p.id !== provider)" :key="p.id" :value="p.id">{{ p.name }}</option>
      </select>
      <label class="form-label small mb-0">Manga id</label>
      <input v-model.trim="form.from_manga_id" class="form-control form-control-sm mb-2" placeholder="the provider's manga id" />
      <label class="form-label small mb-0">Chapters</label>
      <input v-model.trim="form.chapters" class="form-control form-control-sm" placeholder="every unavailable one, or 1-2, 10-" />
  </FormModal>
</template>

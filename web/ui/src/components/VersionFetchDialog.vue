<script setup lang="ts">
import { reactive } from 'vue'
import client, { ok } from '@/api/client'
import type { ChangeResponse, VersionFetchRequest } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

// gets a library manga's chapters (the selected ones, else every one) from another provider
// as versions (MANGA-102): pick where from, then the plan dialog shows what it gets and
// starts the job; the chapters in use stay
const props = defineProps<{ open: boolean; manga: number; title: string; provider?: string; paths: string[] }>()
const emit = defineEmits<{ close: [] }>()

const providers = useProviders()
const form = reactive({ from: '', from_manga_id: '' })

function body(): VersionFetchRequest {
  const b: VersionFetchRequest = { from: form.from }
  if (form.from_manga_id) b.from_manga_id = form.from_manga_id
  if (props.paths.length) b.chapters = props.paths
  return b
}

// the fetch's plan as the plan dialog's (no hash: the job checks again when it runs)
async function run(apply: boolean): Promise<ChangeResponse> {
  const r = await ok(client.POST('/v1/library/mangas/{id}/versions/fetch', { params: { path: { id: props.manga }, query: apply ? { apply: true } : {} }, body: body() }))
  const from = `${providers.name(r.from ?? form.from)}${r.from_manga_title ? ` "${r.from_manga_title}"` : ''}`
  return {
    applied: apply,
    plan: { kind: 'version-fetch', hash: '', summary: `${r.found.length} chapters from ${from}, as versions`, lines: r.lines, warnings: r.warnings, nothing: !r.found.length, detail: r },
    result: apply ? { kind: 'version-fetch', summary: r.job ? `Queued: ${r.job.title}` : 'Nothing to get.' } : undefined
  }
}

function submit() {
  emit('close')
  usePlan().open({ title: `Get versions of ${props.title}'s chapters`, verb: 'Get them', run })
}
</script>

<template>
  <FormModal title="Get versions from another provider" :open="open" submit-text="Plan" :disabled="!form.from" size="lg" @close="emit('close')" @submit="submit">
    <p class="small text-secondary">
      {{ paths.length ? `The ${paths.length} selected chapters` : 'Every chapter' }} of {{ title }} from another provider's manga (matched by number), kept as versions next to the
      ones you have, which stay in use: switch with "Use this" under a chapter.
    </p>
    <MultiSearch storage-key="mangal.fill.providers" :query="title" :exclude="provider" :picked="`${form.from}/${form.from_manga_id}`" @pick="(p, m) => Object.assign(form, { from: p, from_manga_id: m.id })" />
    <label class="form-label small mb-0">Provider</label>
    <select v-model="form.from" class="form-select form-select-sm mb-2" data-test="version-fetch-from">
      <option v-for="p in providers.enabled" :key="p.id" :value="p.id">{{ p.name }}</option>
    </select>
    <label class="form-label small mb-0">Manga id</label>
    <input v-model.trim="form.from_manga_id" class="form-control form-control-sm" placeholder="the provider's manga id (without it, a search of the title)" />
  </FormModal>
</template>

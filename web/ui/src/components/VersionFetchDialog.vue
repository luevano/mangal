<script setup lang="ts">
import HelpText from '@/components/HelpText.vue'
import { computed, reactive, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { ChangeResponse, VersionFetchRequest } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import { fillSpec } from '@/composables/fill'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

// a library manga and another provider (MANGA-102): pick the provider's manga, then what to
// do with it: versions of the chapters (the given ones, else every one; the chapters in use
// stay), the chapters the source can't get (the provider page's fill), or make it the
// manga's source (a move, source only). Given chapters: versions only. The plan dialog follows.
const props = defineProps<{ open: boolean; manga: number; title: string; provider?: string; sourceMangaId?: string; paths: string[]; chapters?: number }>()
const emit = defineEmits<{ close: [] }>()

const providers = useProviders()
const st = useStatus()
const form = reactive({ from: '', from_manga_id: '', mode: 'versions' as 'versions' | 'fill' | 'source' })

const modes = computed(() => {
  if (props.paths.length) return []
  const out: { value: typeof form.mode; label: string; help: string }[] = []
  if (props.chapters && st.allows('POST /v1/library/mangas/{id}/versions/fetch'))
    out.push({ value: 'versions', label: 'Get versions of your chapters', help: `Every chapter matched by number, kept next to yours. Yours stay in use.` })
  if (props.provider && props.sourceMangaId && st.allows('POST /v1/providers/{provider}/fill'))
    out.push({ value: 'fill', label: "Get the chapters you don't have", help: `Those ${providers.name(props.provider)} can't download, into this manga's folder.` })
  if (st.allows('POST /v1/library/move')) out.push({ value: 'source', label: "Make it this manga's source", help: 'New chapters and the watch come from it; the title and folder stay.' })
  return out
})
// opening starts at the first offered; a choice no longer offered falls back to it
watch(
  [() => props.open, modes],
  ([open], [wasOpen]) => {
    if (modes.value.length && ((open && !wasOpen) || !modes.value.some((m) => m.value === form.mode))) form.mode = modes.value[0]!.value
  },
  { immediate: true }
)
const mode = computed(() => (props.paths.length ? 'versions' : form.mode))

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
  const plan = usePlan()
  if (mode.value === 'fill') {
    const b = () => ({ manga_id: props.sourceMangaId!, from: form.from, ...(form.from_manga_id ? { from_manga_id: form.from_manga_id } : {}) })
    plan.open(fillSpec(props.provider!, b, props.title))
  } else if (mode.value === 'source') {
    const b: Record<string, unknown> = { manga: props.manga, provider: form.from, full: false }
    if (form.from_manga_id) b.manga_id = form.from_manga_id
    else b.query = props.title
    plan.open({ title: `Make ${providers.name(form.from)} the source of ${props.title}`, verb: 'Move', run: change('POST', '/library/move', b) })
  } else {
    plan.open({ title: props.paths.length === 1 ? `Get a version of ${props.title}'s chapter` : `Get versions of ${props.title}'s chapters`, verb: 'Get them', run })
  }
}
</script>

<template>
  <FormModal :title="paths.length ? 'Get versions from another provider' : 'From another provider'" :open="open" submit-text="Plan" :disabled="!form.from" size="lg" @close="emit('close')" @submit="submit">
    <HelpText v-if="paths.length" class="mt-0 mb-2">{{ paths.length === 1 ? 'This chapter' : `The ${paths.length} selected chapters` }}, matched by number, kept as versions. Yours stay in use.</HelpText>
    <fieldset v-if="modes.length" class="mb-3" data-test="fetch-modes">
      <div v-for="m in modes" :key="m.value" class="form-check">
        <input :id="`fetch-mode-${m.value}`" v-model="form.mode" class="form-check-input" type="radio" :value="m.value" :data-test="`fetch-mode-${m.value}`" />
        <label class="form-check-label" :for="`fetch-mode-${m.value}`">{{ m.label }}</label>
        <HelpText class="mt-0">{{ m.help }}</HelpText>
      </div>
    </fieldset>
    <MultiSearch storage-key="mangal.fill.providers" :query="title" :exclude="provider" :picked="`${form.from}/${form.from_manga_id}`" @pick="(p, m) => Object.assign(form, { from: p, from_manga_id: m.id })" />
    <div class="row g-2 mb-2">
      <div class="col-sm-6">
        <label class="form-label small mb-0">Provider</label>
        <select v-model="form.from" class="form-select form-select-sm" data-test="version-fetch-from">
          <option v-for="p in providers.enabled" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </div>
      <div class="col-sm-6">
        <label class="form-label small mb-0">Manga id</label>
        <input v-model.trim="form.from_manga_id" class="form-control form-control-sm" placeholder="optional: the title is searched" />
      </div>
    </div>
  </FormModal>
</template>

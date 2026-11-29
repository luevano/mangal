<script setup lang="ts">
import { reactive, watch } from 'vue'
import client, { ok } from '@/api/client'
import type { Tracking } from '@/api/schemas'
import SiteIcon from '@/components/SiteIcon.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import LoadState from '@/components/LoadState.vue'

// a library manga's tracking: per tracker on/off, the start date and the chapters read
// (the read history's suggestion when it's not tracked yet); reads sync only where it's on
const props = defineProps<{ manga: number }>()
const codes: Record<string, string> = { anilist: 'al', kitsu: 'kt', myanimelist: 'mal' }
const action = useAction()

const list = useLoad(() => ok(client.GET('/v1/library/mangas/{id}/tracking', { params: { path: { id: props.manga } } })), [() => props.manga])
const form = reactive<Record<string, { on: boolean; started: string; read: number | '' }>>({})
const shown = (t: Tracking) => (t.tracked ? t.progress : t.suggestion)
watch(list.data, (l) => {
  for (const t of l ?? []) form[t.tracker] = { on: t.tracked, started: t.started ?? '', read: shown(t) }
})

const changed = (t: Tracking) => {
  const f = form[t.tracker]
  if (!f) return false
  return f.on !== t.tracked || (f.on && (f.read !== shown(t) || f.started !== (t.started ?? '')))
}

async function save(t: Tracking) {
  const f = form[t.tracker]
  if (!f) return
  const path = { id: props.manga, tracker: t.tracker }
  if (!f.on) {
    await action.run(() => ok(client.DELETE('/v1/library/mangas/{id}/tracking/{tracker}', { params: { path } })), `${t.name}: not tracked`)
  } else {
    // only what changed is set exactly, the rest syncs as a read (never lowering)
    const body: { progress?: number; started?: string } = {}
    if (f.read !== '' && f.read !== shown(t)) body.progress = Number(f.read)
    if (f.started !== (t.started ?? '')) body.started = f.started
    await action.run(
      () => ok(client.PUT('/v1/library/mangas/{id}/tracking/{tracker}', { params: { path }, body })),
      (r) => (r.error ? `${r.name}: saved, not sent (${r.error})` : `${r.name}: ${r.progress} chapters read${r.synced ? ', sent' : ''}`)
    )
  }
  list.load()
}
</script>

<template>
  <LoadState :loading="list.loading.value && !list.data.value" :error="list.error.value" />
  <ul v-if="list.data.value" class="list-group" data-test="tracking">
    <li v-for="t in list.data.value" :key="t.tracker" class="list-group-item small" :data-test="`tracking-${t.tracker}`">
      <div v-if="form[t.tracker]" class="d-flex align-items-center gap-2">
        <div class="form-check form-switch mb-0 me-auto">
          <input :id="`track-${t.tracker}`" v-model="form[t.tracker]!.on" class="form-check-input" type="checkbox" role="switch" :disabled="!t.id && !t.tracked" />
          <label class="form-check-label" :for="`track-${t.tracker}`"><SiteIcon :source="codes[t.tracker]" /> {{ t.name }}</label>
        </div>
        <button v-if="changed(t)" class="btn btn-sm btn-primary py-0" :disabled="action.busy.value" data-test="tracking-save" @click="save(t)">Save</button>
      </div>
      <div class="text-secondary">
        <span v-if="!t.id">No id: Links (or a binding) first</span>
        <span v-else>id {{ t.id }}</span>
        <span v-if="!t.enabled"> · off (read.history.{{ t.tracker }})</span>
        <span v-else-if="!t.account"> · not logged in (Accounts)</span>
        <span v-else> · as {{ t.account }}</span>
      </div>
      <div v-if="form[t.tracker]?.on" class="row g-2 mt-1">
        <div class="col-6">
          <label class="form-label mb-0" :for="`started-${t.tracker}`">Started</label>
          <input :id="`started-${t.tracker}`" v-model="form[t.tracker]!.started" type="date" class="form-control form-control-sm" title="empty: the next read sets it" />
        </div>
        <div class="col-6">
          <label class="form-label mb-0" :for="`read-${t.tracker}`">Chapters read</label>
          <input :id="`read-${t.tracker}`" v-model.number="form[t.tracker]!.read" type="number" min="0" class="form-control form-control-sm" :placeholder="String(t.suggestion)" :title="`read history: ${t.suggestion}; set exactly there when changed`" />
        </div>
      </div>
    </li>
  </ul>
</template>

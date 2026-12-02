<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import type { MetadataResult, Tracking } from '@/api/schemas'
import MetadataPicker from '@/components/MetadataPicker.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import LoadState from '@/components/LoadState.vue'
import { markReads, marked } from '@/composables/markReads'
import { useStatus } from '@/stores/status'

// a manga's tracking: per tracker on/off, the start date and the chapters read (the read
// history's suggestion when it's not tracked yet); reads sync only where it's on. A library
// manga (manga), or a provider's manga (provider, mangaId): its library manga's when the
// library has it, else its own until it joins the library. Your tracking can use your own id
// of the manga on a tracker (searched for title), instead of the manga's.
const props = defineProps<{ manga?: number; provider?: string; mangaId?: string; title?: string }>()
// marked: chapters were marked read here (the tracker's count applied)
const emit = defineEmits<{ marked: [] }>()
const st = useStatus()
const codes: Record<string, string> = { anilist: 'al', kitsu: 'kt', myanimelist: 'mal' }
const action = useAction()
// remote asks the trackers what they have (a request each), on demand
const remote = ref(false)

const byProvider = computed(() => !props.manga)
function get() {
  const query = { remote: remote.value || undefined }
  if (byProvider.value) {
    return ok(client.GET('/v1/providers/{provider}/tracking', { params: { path: { provider: props.provider! }, query: { ...query, manga_id: props.mangaId! } } }))
  }
  return ok(client.GET('/v1/library/mangas/{id}/tracking', { params: { path: { id: props.manga! }, query } }))
}
const list = useLoad(get, [() => props.manga, () => props.provider, () => props.mangaId, remote])
const form = reactive<Record<string, { on: boolean; started: string; read: number | '' }>>({})
// base is what the form starts from: the row when tracked, else the read history's suggestion
// and what the tracker has (once asked), so turning it on shows it and saving sends nothing more
function base(t: Tracking): { read: number; started: string } {
  if (t.tracked) return { read: t.progress, started: t.started ?? '' }
  const r = t.remote?.found ? t.remote : undefined
  return { read: Math.max(t.suggestion, r?.progress ?? 0), started: r?.started ?? '' }
}
watch(list.data, (l) => {
  for (const t of l ?? []) {
    const b = base(t)
    form[t.tracker] = { on: t.tracked, started: b.started, read: b.read }
  }
})
const anyTracked = computed(() => list.data.value?.some((t) => t.tracked) ?? false)
const there = (r: NonNullable<Tracking['remote']>) =>
  r.found ? `There: ${r.progress} read${r.started ? ` since ${r.started}` : ''}${r.status ? ` (${r.status.toLowerCase()})` : ''}` : 'There: not in the list'

const changed = (t: Tracking) => {
  const f = form[t.tracker]
  if (!f) return false
  const b = base(t)
  return f.on !== t.tracked || (f.on && (f.read !== b.read || f.started !== b.started))
}

async function save(t: Tracking) {
  const f = form[t.tracker]
  if (!f) return
  const provider = { path: { provider: props.provider!, tracker: t.tracker }, query: { manga_id: props.mangaId! } }
  const library = { path: { id: props.manga!, tracker: t.tracker } }
  if (!f.on) {
    await action.run(
      () =>
        byProvider.value
          ? ok(client.DELETE('/v1/providers/{provider}/tracking/{tracker}', { params: provider }))
          : ok(client.DELETE('/v1/library/mangas/{id}/tracking/{tracker}', { params: library })),
      `${t.name}: not tracked`
    )
  } else {
    // only what changed is set exactly, the rest syncs as a read (never lowering)
    const b = base(t)
    const body: { progress?: number; started?: string } = {}
    if (f.read !== '' && f.read !== b.read) body.progress = Number(f.read)
    if (f.started !== b.started) body.started = f.started
    await action.run(
      () =>
        byProvider.value
          ? ok(client.PUT('/v1/providers/{provider}/tracking/{tracker}', { params: provider, body }))
          : ok(client.PUT('/v1/library/mangas/{id}/tracking/{tracker}', { params: library, body })),
      (r) => (r.error ? `${r.name}: saved, not sent (${r.error})` : `${r.name}: ${r.progress} chapters read${r.synced ? ', sent' : r.pending ? ', pending' : ''}`)
    )
  }
  list.load()
}

// ahead is the tracker's chapters read when it has more than the read history, else 0
const ahead = (t: Tracking) => (t.remote?.found && t.remote.progress > t.suggestion ? t.remote.progress : 0)

// markAhead marks every chapter up to the tracker's count read here, not sent back (it has them)
async function markAhead(t: Tracking) {
  const n = ahead(t)
  const target = byProvider.value ? { provider: props.provider!, manga_id: props.mangaId! } : { library_manga: props.manga! }
  if (await action.run(() => markReads(target, `-${n}`, false, false), (r) => marked(r))) {
    list.load()
    emit('marked')
  }
}

// pickFor is the tracker whose id is being searched
const pickFor = ref<Tracking>()
const canSearch = computed(() => st.allows('GET /v1/metadata/{source}/search'))

// setID makes id your own id there ('' or the manga's: the manga's again), tracking it
async function setID(t: Tracking, id: string) {
  pickFor.value = undefined
  const body = { id: id === t.id ? '' : id }
  const provider = { path: { provider: props.provider!, tracker: t.tracker }, query: { manga_id: props.mangaId! } }
  const library = { path: { id: props.manga!, tracker: t.tracker } }
  await action.run(
    () =>
      byProvider.value
        ? ok(client.PUT('/v1/providers/{provider}/tracking/{tracker}', { params: provider, body }))
        : ok(client.PUT('/v1/library/mangas/{id}/tracking/{tracker}', { params: library, body })),
    (r) => (r.error ? `${r.name}: saved, not sent (${r.error})` : `${r.name}: ${r.own_id ? `your id ${r.own_id}` : `the manga's id ${r.id}`}${r.synced ? ', sent' : ''}`)
  )
  list.load()
}
const picked = (r: MetadataResult) => pickFor.value && setID(pickFor.value, r.id)
// pickID searches the tracker, or without browse (the server won't ask the sites) takes the id typed
function pickID(t: Tracking) {
  if (canSearch.value) {
    pickFor.value = t
    return
  }
  const id = window.prompt(`Your ${t.name} id of it (the number in its ${t.name} address)`, t.own_id || t.id || '')?.trim()
  if (id) setID(t, id)
}

async function sendNow() {
  await action.run(
    () =>
      byProvider.value
        ? ok(client.POST('/v1/providers/{provider}/tracking/sync', { params: { path: { provider: props.provider! }, query: { manga_id: props.mangaId! } } }))
        : ok(client.POST('/v1/library/mangas/{id}/tracking/sync', { params: { path: { id: props.manga! } } })),
    (r) => `Sent ${r.sent}, ${r.pending} pending${r.error ? ` (${r.error})` : ''}`
  )
  list.load()
}
</script>

<template>
  <LoadState :loading="list.loading.value && !list.data.value" :error="list.error.value" />
  <template v-if="list.data.value">
    <div class="d-flex flex-wrap gap-2 mb-2">
      <button class="btn btn-sm btn-outline-secondary py-0" :disabled="list.loading.value" data-test="tracking-remote" title="What the trackers have (a request to each)" @click="remote ? list.load() : (remote = true)">
        <i class="bi bi-cloud-download me-1" />Ask the trackers
      </button>
      <button v-if="anyTracked" class="btn btn-sm btn-outline-secondary py-0" :disabled="action.busy.value" data-test="tracking-sync" title="Send it now, checked against the trackers (and anything pending)" @click="sendNow">
        <i class="bi bi-arrow-repeat me-1" />Send now
      </button>
    </div>
    <ul class="list-group" data-test="tracking">
      <li v-for="t in list.data.value" :key="t.tracker" class="list-group-item small" :data-test="`tracking-${t.tracker}`">
        <div v-if="form[t.tracker]" class="d-flex align-items-center gap-2">
          <div class="form-check form-switch mb-0 me-auto">
            <input :id="`track-${t.tracker}`" v-model="form[t.tracker]!.on" class="form-check-input" type="checkbox" role="switch" :disabled="!t.id && !t.own_id && !t.tracked" />
            <label class="form-check-label" :for="`track-${t.tracker}`"><SiteIcon :source="codes[t.tracker]" /> {{ t.name }}</label>
          </div>
          <span v-if="t.pending" class="badge text-bg-warning" data-test="tracking-pending" title="The tracker doesn't have it yet: sent on the next read, login or Send now">pending</span>
          <button v-if="changed(t)" class="btn btn-sm btn-primary py-0" :disabled="action.busy.value" data-test="tracking-save" @click="save(t)">Save</button>
        </div>
        <div class="text-secondary">
          <span v-if="t.own_id" data-test="tracking-own-id" title="your own id: only your tracking uses it">your id {{ t.own_id }}</span>
          <span v-else-if="!t.id">No id: {{ t.library_manga ? 'Links (or a binding)' : 'Bind' }} first, or pick yours</span>
          <span v-else>id {{ t.id }}</span>
          <button class="btn btn-link btn-sm p-0 ms-1 align-baseline" :disabled="action.busy.value" data-test="tracking-pick-id" :title="`Your own id of it on ${t.name}: search it (or type the id)`" @click="pickID(t)">
            {{ t.own_id || t.id ? 'change' : 'pick yours' }}
          </button>
          <button v-if="t.own_id && t.id" class="btn btn-link btn-sm p-0 ms-1 align-baseline" :disabled="action.busy.value" data-test="tracking-manga-id" :title="`Back to the manga's id ${t.id} (its link or binding)`" @click="setID(t, '')">
            use the manga's ({{ t.id }})
          </button>
          <span v-if="!t.enabled"> · off (your read.history.{{ t.tracker }})</span>
          <span v-else-if="!t.account"> · not logged in (Accounts)</span>
          <span v-else> · as {{ t.account }}</span>
        </div>
        <div v-if="t.remote_error" class="text-secondary" data-test="tracking-there">There: {{ t.remote_error }}</div>
        <div v-else-if="t.remote" class="text-secondary" data-test="tracking-there">{{ there(t.remote) }}</div>
        <button
          v-if="ahead(t) && st.allows('POST /v1/history/mark')"
          class="btn btn-sm btn-outline-primary py-0 mt-1"
          :disabled="action.busy.value"
          data-test="tracking-mark-ahead"
          :title="`${t.name} has ${ahead(t)} read, the read history ${t.suggestion}: every chapter up to ${ahead(t)} read here`"
          @click="markAhead(t)"
        >
          <i class="bi bi-check2-all me-1" />Mark 1–{{ ahead(t) }} read
        </button>
        <div v-if="form[t.tracker]?.on" class="row g-2 mt-1">
          <div class="col-6">
            <label class="form-label mb-0" :for="`started-${t.tracker}`">Started</label>
            <input :id="`started-${t.tracker}`" v-model="form[t.tracker]!.started" type="date" class="form-control form-control-sm" title="empty: the tracker's, else the next read sets it" />
          </div>
          <div class="col-6">
            <label class="form-label mb-0" :for="`read-${t.tracker}`">Chapters read</label>
            <input :id="`read-${t.tracker}`" v-model.number="form[t.tracker]!.read" type="number" min="0" class="form-control form-control-sm" :placeholder="String(t.suggestion)" :title="`read history: ${t.suggestion}; set exactly there when changed`" />
          </div>
        </div>
      </li>
    </ul>
    <MetadataPicker
      :open="!!pickFor"
      :title="`Your ${pickFor?.name ?? ''} id of ${title ?? 'the manga'}`"
      :query="title"
      :source="pickFor && codes[pickFor.tracker]"
      :sources="pickFor && [codes[pickFor.tracker]!]"
      @close="pickFor = undefined"
      @pick="picked"
    />
  </template>
</template>

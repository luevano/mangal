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
import SettingLink from '@/components/SettingLink.vue'

// a manga's tracking: per tracker on/off, the status, score (in your format there), start
// and finish dates, private and the chapters read (the read history's suggestion when it's
// not tracked yet); reads sync only where it's on. A library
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
type Fields = { read: number | ''; started: string; finished: string; status: string; score: number; private: boolean }
const form = reactive<Record<string, Fields & { on: boolean; there: boolean }>>({})
// nearest is the choice of the score (a score is never shown as none)
function nearest(t: Tracking, score: number): number {
  const choices = t.scores ?? []
  if (score <= 0 || choices.length < 2) return score
  return choices.slice(1).reduce((best, c) => (Math.abs(c.raw - score) < Math.abs(best.raw - score) ? c : best)).raw
}
// base is what the form starts from: the row when tracked, else the read history's suggestion
// and what the tracker has (once asked), so turning it on shows it and saving sends nothing more
function base(t: Tracking): Fields {
  let b: Fields = { read: t.suggestion, started: '', finished: '', status: '', score: 0, private: false }
  const r = t.remote?.found ? t.remote : undefined
  if (t.tracked) b = { read: t.progress, started: t.started ?? '', finished: t.finished ?? '', status: t.status ?? '', score: t.score ?? 0, private: !!t.private }
  else if (r) b = { read: Math.max(t.suggestion, r.progress), started: r.started ?? '', finished: r.finished ?? '', status: r.list_status ?? '', score: r.score ?? 0, private: !!r.private }
  return { ...b, score: nearest(t, b.score) }
}
watch(list.data, (l) => {
  for (const t of l ?? []) form[t.tracker] = { ...base(t), on: t.tracked, there: false }
})
const statusName = (s: string) => s.replace(/_/g, ' ')

// why a tracker is off (its off): the user's switch, or the server's
function offTitle(t: Tracking): string {
  if (t.off === 'not_set_up') return `${t.name} isn't set up on the server (its client id, Config)`
  if (t.off === 'server') return `Off on the server: metadata.${t.tracker}.enabled (Config)`
  return `Off: your read.history.${t.tracker} (Config)`
}
const anyTracked = computed(() => list.data.value?.some((t) => t.tracked) ?? false)
const there = (r: NonNullable<Tracking['remote']>) =>
  r.found
    ? `There: ${r.progress}${r.chapters ? ` of ${r.chapters}` : ''} read${r.started ? ` since ${r.started}` : ''}${r.finished ? `, finished ${r.finished}` : ''}${r.status ? ` (${r.status.toLowerCase()})` : ''}`
    : 'There: not in the list'

// body is what changed from base, set exactly (the rest syncs as a read, never lowering)
function body(t: Tracking) {
  const f = form[t.tracker]!
  const b = base(t)
  const out: { progress?: number; started?: string; finished?: string; status?: Tracking['status']; score?: number; private?: boolean } = {}
  if (f.read !== '' && f.read !== b.read) out.progress = Number(f.read)
  if (f.started !== b.started) out.started = f.started
  if (f.finished !== b.finished) out.finished = f.finished
  if (f.status && f.status !== b.status) out.status = f.status as Tracking['status']
  if (f.score !== b.score) out.score = f.score
  if (t.has_private && f.private !== b.private) out.private = f.private
  return out
}

const changed = (t: Tracking) => {
  const f = form[t.tracker]
  if (!f) return false
  return f.on !== t.tracked || (f.on && Object.keys(body(t)).length > 0)
}

async function save(t: Tracking) {
  const f = form[t.tracker]
  if (!f) return
  const provider = { path: { provider: props.provider!, tracker: t.tracker }, query: { manga_id: props.mangaId! } }
  const library = { path: { id: props.manga!, tracker: t.tracker } }
  if (!f.on) {
    const there = f.there ? { on_tracker: true } : {}
    await action.run(
      () =>
        byProvider.value
          ? ok(client.DELETE('/v1/providers/{provider}/tracking/{tracker}', { params: { ...provider, query: { ...provider.query, ...there } } }))
          : ok(client.DELETE('/v1/library/mangas/{id}/tracking/{tracker}', { params: { ...library, query: there } })),
      f.there ? `${t.name}: not tracked, removed there` : `${t.name}: not tracked`
    )
  } else {
    const req = body(t)
    await action.run(
      () =>
        byProvider.value
          ? ok(client.PUT('/v1/providers/{provider}/tracking/{tracker}', { params: provider, body: req }))
          : ok(client.PUT('/v1/library/mangas/{id}/tracking/{tracker}', { params: library, body: req })),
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
      <span class="small fw-semibold align-self-center" title="Your own entry on each tracker, for you alone (the metadata ids under the title are the same for everyone)" data-test="tracking-title"><i class="bi bi-person me-1" />Your tracking</span>
      <button class="btn btn-sm btn-outline-secondary py-0" :disabled="list.loading.value" data-test="tracking-remote" title="What the trackers have (a request to each)" @click="remote ? list.load() : (remote = true)">
        <i class="bi bi-cloud-download me-1" />Ask the trackers
      </button>
      <button v-if="anyTracked" class="btn btn-sm btn-outline-secondary py-0" :disabled="action.busy.value" data-test="tracking-sync" title="Send it now, checked against the trackers (and anything pending)" @click="sendNow">
        <i class="bi bi-arrow-repeat me-1" />Send now
      </button>
    </div>
    <ul class="list-group" data-test="tracking">
      <li v-for="t in list.data.value" :key="t.tracker" class="list-group-item small" :data-test="`tracking-${t.tracker}`">
        <div v-if="form[t.tracker]" class="d-flex flex-wrap align-items-center column-gap-2">
          <div class="form-check form-switch mb-0" :title="t.enabled && !t.account && !t.tracked ? `Not logged in to ${t.name}: turned on, it's saved and sent when you log in` : undefined">
            <input :id="`track-${t.tracker}`" v-model="form[t.tracker]!.on" class="form-check-input" type="checkbox" role="switch" :disabled="!t.id && !t.own_id && !t.tracked" />
            <label class="form-check-label" :for="`track-${t.tracker}`"><SiteIcon :source="codes[t.tracker]" /> {{ t.name }}</label>
          </div>
          <div class="text-secondary me-auto">
            <span v-if="t.own_id" data-test="tracking-own-id" title="Your own id: only your tracking uses it">your id {{ t.own_id }}</span>
            <span v-else-if="!t.id" :title="'No id yet: Bind gets one, or pick yours'">no id</span>
            <span v-else>id {{ t.id }}</span>
            ·
            <button class="btn btn-link btn-sm p-0 align-baseline" :disabled="action.busy.value" data-test="tracking-pick-id" :title="`Your own id of it on ${t.name}: search it (or type the id)`" @click="pickID(t)">
              {{ t.own_id || t.id ? 'change' : 'pick' }}
            </button>
            <template v-if="t.own_id && t.id">
              ·
              <button class="btn btn-link btn-sm p-0 align-baseline" :disabled="action.busy.value" data-test="tracking-manga-id" :title="`Back to the manga's id ${t.id} (its link or binding)`" @click="setID(t, '')">use {{ t.id }}</button>
            </template>
          </div>
          <SettingLink v-if="!t.enabled" class="ms-auto" :to="{ name: 'config', query: { q: `.${t.tracker}` } }" :title="offTitle(t)" data-test="tracking-off">{{ t.off === 'not_set_up' ? 'not set up' : 'off' }}</SettingLink>
          <SettingLink v-else-if="!t.account" class="ms-auto" :to="{ name: 'accounts' }" icon="bi-box-arrow-in-right" :title="`Not logged in to ${t.name} (Accounts)`" data-test="tracking-login">log in</SettingLink>
          <span v-else class="text-secondary text-truncate ms-auto" :title="`Logged in as ${t.account}`">{{ t.account }}</span>
          <span v-if="t.pending" class="badge text-bg-warning" data-test="tracking-pending" title="The tracker doesn't have it yet: sent on the next read, login or Send now">pending</span>
          <button v-if="changed(t)" class="btn btn-sm btn-primary py-0" :disabled="action.busy.value" data-test="tracking-save" @click="save(t)">Save</button>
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
        <div v-if="t.tracked && form[t.tracker] && !form[t.tracker]!.on" class="form-check mt-1">
          <input :id="`there-${t.tracker}`" v-model="form[t.tracker]!.there" class="form-check-input" type="checkbox" data-test="tracking-remove-there" />
          <label class="form-check-label" :for="`there-${t.tracker}`">Remove it from your {{ t.name }} list too</label>
        </div>
        <div v-if="form[t.tracker]?.on" class="row g-2 mt-1">
          <div class="col-6">
            <label class="form-label mb-0" :for="`status-${t.tracker}`">Status</label>
            <select :id="`status-${t.tracker}`" v-model="form[t.tracker]!.status" class="form-select form-select-sm" title="a read sets reading, the last chapter completed">
              <option value="" disabled>-</option>
              <option v-for="s in t.statuses ?? []" :key="s" :value="s">{{ statusName(s) }}</option>
            </select>
          </div>
          <div class="col-6">
            <label class="form-label mb-0" :for="`score-${t.tracker}`">Score</label>
            <select :id="`score-${t.tracker}`" v-model.number="form[t.tracker]!.score" class="form-select form-select-sm" :title="`your score format there: ${t.score_format}`">
              <option v-for="c in t.scores ?? []" :key="c.raw" :value="c.raw">{{ c.label }}</option>
            </select>
          </div>
          <div v-for="d in ['started', 'finished'] as const" :key="d" class="col-6">
            <label class="form-label mb-0" :for="`${d}-${t.tracker}`">{{ d === 'started' ? 'Started' : 'Finished' }}</label>
            <div class="input-group input-group-sm">
              <input :id="`${d}-${t.tracker}`" v-model="form[t.tracker]![d]" type="date" class="form-control" :max="new Date().toISOString().slice(0, 10)" :title="d === 'started' ? 'empty: the next read sets it' : 'the last chapter read sets it'" />
              <button v-if="form[t.tracker]![d]" class="btn btn-outline-secondary" type="button" :data-test="`tracking-clear-${d}`" :title="`Clear it (on ${t.name} too)`" @click="form[t.tracker]![d] = ''">
                <i class="bi bi-x-lg" />
              </button>
            </div>
          </div>
          <div class="col-6">
            <label class="form-label mb-0" :for="`read-${t.tracker}`">Chapters read</label>
            <input :id="`read-${t.tracker}`" v-model.number="form[t.tracker]!.read" type="number" min="0" class="form-control form-control-sm" :placeholder="String(t.suggestion)" :title="`read history: ${t.suggestion}; set exactly there when changed`" />
          </div>
          <div v-if="t.has_private" class="col-6 d-flex align-items-end">
            <div class="form-check form-switch mb-1">
              <input :id="`private-${t.tracker}`" v-model="form[t.tracker]!.private" class="form-check-input" type="checkbox" role="switch" />
              <label class="form-check-label" :for="`private-${t.tracker}`">Private</label>
            </div>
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

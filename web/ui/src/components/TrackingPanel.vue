<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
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
import TrackerReadsBar from '@/components/TrackerReadsBar.vue'
import DropMenu from '@/components/DropMenu.vue'

// a manga's tracking: per tracker on/off, the status, score (in your format there), start
// and finish dates, private and the chapters read (the read history's suggestion when it's
// not tracked yet); reads sync only where it's on. A library
// manga (manga), or a provider's manga (provider, mangaId): its library manga's when the
// library has it, else its own until it joins the library. Your tracking can use your own id
// of the manga on a tracker (searched for title), instead of the manga's.
const props = defineProps<{ manga?: number; provider?: string; mangaId?: string; title?: string }>()
// marked: chapters were marked read here (the tracker's count applied)
// link: a tracker without the manga's id, its site's code: the page's badges bind it (the
// one place links change)
const emit = defineEmits<{ marked: []; link: [source: string] }>()
const st = useStatus()
const { t, te } = useI18n()
const codes: Record<string, string> = {
  anilist: 'al',
  kitsu: 'kt',
  myanimelist: 'mal',
  mangaupdates: 'mu'
}
const action = useAction()
const dateFields = (tr: Tracking) => (tr.no_dates ? [] : (['started', 'finished'] as const))
// remote asks the trackers what they have (a request each), on demand
const remote = ref(false)

const byProvider = computed(() => !props.manga)
function get() {
  const query = { remote: remote.value || undefined }
  if (byProvider.value) {
    return ok(
      client.GET('/v1/providers/{provider}/tracking', {
        params: {
          path: { provider: props.provider! },
          query: { ...query, manga_id: props.mangaId! }
        }
      })
    )
  }
  return ok(
    client.GET('/v1/library/mangas/{id}/tracking', {
      params: { path: { id: props.manga! }, query }
    })
  )
}
const list = useLoad(get, [() => props.manga, () => props.provider, () => props.mangaId, remote])
type Fields = {
  read: number | ''
  started: string
  finished: string
  status: string
  score: number
  private: boolean
}
const form = reactive<Record<string, Fields & { on: boolean; there: boolean }>>({})
// nearest is the choice of the score (a score is never shown as none)
function nearest(tr: Tracking, score: number): number {
  const choices = tr.scores ?? []
  if (score <= 0 || choices.length < 2) return score
  return choices
    .slice(1)
    .reduce((best, c) => (Math.abs(c.raw - score) < Math.abs(best.raw - score) ? c : best)).raw
}
// base is what the form starts from: the row when tracked, else the read history's suggestion
// and what the tracker has (once asked), so turning it on shows it and saving sends nothing more
function base(tr: Tracking): Fields {
  let b: Fields = {
    read: tr.suggestion,
    started: '',
    finished: '',
    status: '',
    score: 0,
    private: false
  }
  const r = tr.remote?.found ? tr.remote : undefined
  if (tr.tracked)
    b = {
      read: tr.progress,
      started: tr.started ?? '',
      finished: tr.finished ?? '',
      status: tr.status ?? '',
      score: tr.score ?? 0,
      private: !!tr.private
    }
  else if (r)
    b = {
      read: Math.max(tr.suggestion, r.progress),
      started: r.started ?? '',
      finished: r.finished ?? '',
      status: r.list_status ?? '',
      score: r.score ?? 0,
      private: !!r.private
    }
  return { ...b, score: nearest(tr, b.score) }
}
watch(list.data, (l) => {
  for (const tr of l ?? []) form[tr.tracker] = { ...base(tr), on: tr.tracked, there: false }
})
const statusName = (s: string) =>
  te(`tracking.status.${s}`) ? t(`tracking.status.${s}`) : s.replace(/_/g, ' ')

// why a tracker is off (its off): the user's switch, or the server's
function offTitle(tr: Tracking): string {
  const args = { name: tr.name, tracker: tr.tracker }
  if (tr.off === 'not_set_up') return t('tracking.off.not_set_up', args)
  if (tr.off === 'server') return t('tracking.off.server', args)
  return t('tracking.off.user', args)
}
const anyTracked = computed(() => list.data.value?.some((tr) => tr.tracked) ?? false)
const there = (r: NonNullable<Tracking['remote']>) =>
  r.found
    ? t(r.chapters ? 'tracking.there.read_of' : 'tracking.there.read', {
        progress: r.progress,
        chapters: r.chapters ?? 0
      }) +
      (r.started ? t('tracking.there.since', { date: r.started }) : '') +
      (r.finished ? t('tracking.there.finished', { date: r.finished }) : '') +
      (r.status ? t('tracking.there.status', { status: r.status.toLowerCase() }) : '')
    : t('tracking.there.not_listed')

// body is what changed from base, set exactly (the rest syncs as a read, never lowering)
function body(tr: Tracking) {
  const f = form[tr.tracker]!
  const b = base(tr)
  const out: {
    progress?: number
    started?: string
    finished?: string
    status?: Tracking['status']
    score?: number
    private?: boolean
  } = {}
  if (f.read !== '' && f.read !== b.read) out.progress = Number(f.read)
  if (f.started !== b.started) out.started = f.started
  if (f.finished !== b.finished) out.finished = f.finished
  if (f.status && f.status !== b.status) out.status = f.status as Tracking['status']
  if (f.score !== b.score) out.score = f.score
  if (tr.has_private && f.private !== b.private) out.private = f.private
  return out
}

const changed = (tr: Tracking) => {
  const f = form[tr.tracker]
  if (!f) return false
  return f.on !== tr.tracked || (f.on && Object.keys(body(tr)).length > 0)
}

async function save(tr: Tracking) {
  const f = form[tr.tracker]
  if (!f) return
  const provider = {
    path: { provider: props.provider!, tracker: tr.tracker },
    query: { manga_id: props.mangaId! }
  }
  const library = { path: { id: props.manga!, tracker: tr.tracker } }
  if (!f.on) {
    const there = f.there ? { on_tracker: true } : {}
    await action.run(
      () =>
        byProvider.value
          ? ok(
              client.DELETE('/v1/providers/{provider}/tracking/{tracker}', {
                params: { ...provider, query: { ...provider.query, ...there } }
              })
            )
          : ok(
              client.DELETE('/v1/library/mangas/{id}/tracking/{tracker}', {
                params: { ...library, query: there }
              })
            ),
      t(f.there ? 'tracking.toast.untracked_removed' : 'tracking.toast.untracked', {
        name: tr.name
      })
    )
  } else {
    const req = body(tr)
    await action.run(
      () =>
        byProvider.value
          ? ok(
              client.PUT('/v1/providers/{provider}/tracking/{tracker}', {
                params: provider,
                body: req
              })
            )
          : ok(
              client.PUT('/v1/library/mangas/{id}/tracking/{tracker}', {
                params: library,
                body: req
              })
            ),
      (r) =>
        r.error
          ? t('tracking.toast.not_sent', { name: r.name, error: r.error })
          : t(
              r.synced
                ? 'tracking.toast.read_sent'
                : r.pending
                  ? 'tracking.toast.read_pending'
                  : 'tracking.toast.read',
              { name: r.name, n: r.progress }
            )
    )
  }
  list.load()
}

// ahead is the tracker's chapters read when it has more than the read history, else 0
const ahead = (tr: Tracking) =>
  !tr.numbers_restart && tr.remote?.found && tr.remote.progress > tr.suggestion
    ? tr.remote.progress
    : 0

// markAhead marks every chapter up to the tracker's count read here, not sent back (it has them)
async function markAhead(tr: Tracking) {
  const n = ahead(tr)
  const target = byProvider.value
    ? { provider: props.provider!, manga_id: props.mangaId! }
    : { library_manga: props.manga! }
  if (
    await action.run(
      () => markReads(target, `-${n}`, false, false),
      (r) => marked(r)
    )
  ) {
    list.load()
    emit('marked')
  }
}

// pickFor is the tracker whose id is being searched
const pickFor = ref<Tracking>()
const canSearch = computed(() => st.allows('GET /v1/metadata/{source}/search'))

// setID makes id your own id there ('' or the manga's: the manga's again), tracking it
async function setID(tr: Tracking, id: string) {
  pickFor.value = undefined
  const body = { id: id === tr.id ? '' : id }
  const provider = {
    path: { provider: props.provider!, tracker: tr.tracker },
    query: { manga_id: props.mangaId! }
  }
  const library = { path: { id: props.manga!, tracker: tr.tracker } }
  await action.run(
    () =>
      byProvider.value
        ? ok(client.PUT('/v1/providers/{provider}/tracking/{tracker}', { params: provider, body }))
        : ok(client.PUT('/v1/library/mangas/{id}/tracking/{tracker}', { params: library, body })),
    (r) =>
      r.error
        ? t('tracking.toast.not_sent', { name: r.name, error: r.error })
        : r.own_id
          ? t(r.synced ? 'tracking.toast.own_id_sent' : 'tracking.toast.own_id', {
              name: r.name,
              id: r.own_id
            })
          : t(r.synced ? 'tracking.toast.manga_id_sent' : 'tracking.toast.manga_id', {
              name: r.name,
              id: r.id
            })
  )
  list.load()
}
const picked = (r: MetadataResult) => pickFor.value && setID(pickFor.value, r.id)
// pickID searches the tracker, or without browse (the server won't ask the sites) takes the id typed
function pickID(tr: Tracking) {
  if (canSearch.value) {
    pickFor.value = tr
    return
  }
  const id = window
    .prompt(t('tracking.prompt_id', { name: tr.name }), tr.own_id || tr.id || '')
    ?.trim()
  if (id) setID(tr, id)
}

async function sendNow() {
  await action.run(
    () =>
      byProvider.value
        ? ok(
            client.POST('/v1/providers/{provider}/tracking/sync', {
              params: { path: { provider: props.provider! }, query: { manga_id: props.mangaId! } }
            })
          )
        : ok(
            client.POST('/v1/library/mangas/{id}/tracking/sync', {
              params: { path: { id: props.manga! } }
            })
          ),
    (r) =>
      t(r.error ? 'tracking.toast.sent_error' : 'tracking.toast.sent', {
        sent: r.sent,
        pending: r.pending,
        error: r.error ?? ''
      })
  )
  list.load()
}
</script>

<template>
  <LoadState :loading="list.loading.value && !list.data.value" :error="list.error.value" />
  <template v-if="list.data.value">
    <div class="tracking-head d-flex flex-wrap mb-2">
      <span
        class="small fw-semibold align-self-center"
        :title="`${t('tracking.title_tip')} ${t(
          list.data.value[0]?.library_manga ? 'tracking.scope_library' : 'tracking.scope_online'
        )}`"
        data-test="tracking-title"
        ><i class="bi bi-person me-1" />{{ t('tracking.title') }}</span
      >
      <button
        class="btn btn-sm btn-outline-secondary py-0"
        :disabled="list.loading.value"
        data-test="tracking-remote"
        :title="t('tracking.remote_tip')"
        @click="remote ? list.load() : (remote = true)"
      >
        <i class="bi bi-cloud-download me-1" />{{ t('tracking.remote') }}
      </button>
      <TrackerReadsBar v-if="manga" :key="manga" :manga="manga" />
      <button
        v-if="anyTracked"
        class="btn btn-sm btn-outline-secondary py-0"
        :disabled="action.busy.value"
        data-test="tracking-sync"
        :title="`${t('tracking.sync')}: ${t('tracking.sync_tip')}`"
        :aria-label="t('tracking.sync')"
        @click="sendNow"
      >
        <i class="bi bi-cloud-upload" />
      </button>
    </div>
    <ul class="list-group" data-test="tracking">
      <li
        v-for="tr in list.data.value"
        :key="tr.tracker"
        class="list-group-item small"
        :data-test="`tracking-${tr.tracker}`"
      >
        <div v-if="form[tr.tracker]" class="d-flex flex-wrap align-items-center column-gap-2">
          <div
            class="form-check form-switch mb-0"
            :title="
              tr.enabled && !tr.account && !tr.tracked
                ? t('tracking.logged_out_tip', { name: tr.name })
                : undefined
            "
          >
            <input
              :id="`track-${tr.tracker}`"
              v-model="form[tr.tracker]!.on"
              class="form-check-input"
              type="checkbox"
              role="switch"
              :disabled="!tr.id && !tr.own_id && !tr.tracked"
            />
            <label class="form-check-label" :for="`track-${tr.tracker}`"
              ><SiteIcon :source="codes[tr.tracker]" /> {{ tr.name }}</label
            >
          </div>
          <!-- the manga's id is its badge's (changed there): a row names only yours -->
          <div class="text-secondary me-auto">
            <span v-if="tr.own_id" data-test="tracking-own-id" :title="t('tracking.own_id_tip')">{{
              t('tracking.own_id', { id: tr.own_id })
            }}</span>
            <button
              v-else-if="!tr.id"
              class="opens btn btn-outline-secondary btn-sm py-0"
              :title="t('tracking.link_tip', { name: tr.name })"
              data-test="tracking-link"
              @click="emit('link', codes[tr.tracker]!)"
            >
              {{ t('tracking.link') }}
            </button>
          </div>
          <!-- what comes and goes sits left of the account: nothing on its right moves -->
          <span
            v-if="tr.pending"
            class="badge text-bg-warning"
            data-test="tracking-pending"
            :title="t('tracking.pending_tip')"
            >{{ t('tracking.pending') }}</span
          >
          <button
            v-if="changed(tr)"
            class="btn btn-sm btn-primary py-0"
            :disabled="action.busy.value"
            data-test="tracking-save"
            @click="save(tr)"
          >
            {{ t('tracking.save') }}
          </button>
          <SettingLink
            v-if="!tr.enabled"
            :to="{ name: 'config', query: { q: `.${tr.tracker}` } }"
            :title="offTitle(tr)"
            data-test="tracking-off"
            >{{
              tr.off === 'not_set_up' ? t('tracking.not_set_up') : t('tracking.off_link')
            }}</SettingLink
          >
          <SettingLink
            v-else-if="!tr.account"
            :to="{ name: 'accounts' }"
            icon="bi-box-arrow-in-right"
            :title="t('tracking.login_tip', { name: tr.name })"
            data-test="tracking-login"
            >{{ t('tracking.login') }}</SettingLink
          >
          <span
            v-else
            class="text-secondary text-truncate"
            :title="t('tracking.account_tip', { account: tr.account })"
            >{{ tr.account }}</span
          >
          <!-- your own entry there, for the rare list that has it as another one -->
          <DropMenu
            toggle-class="btn btn-sm btn-link text-secondary p-0"
            :caret="false"
            align="end"
            :toggle-label="t('tracking.menu', { name: tr.name })"
            :toggle-test="`tracking-menu-${tr.tracker}`"
          >
            <template #toggle><i class="bi bi-three-dots-vertical" /></template>
            <button
              class="opens dropdown-item"
              :disabled="action.busy.value"
              data-test="tracking-pick-id"
              @click="pickID(tr)"
            >
              <i class="bi bi-person-gear me-2" />{{ t('tracking.own_entry', { name: tr.name }) }}
            </button>
            <button
              v-if="tr.own_id && tr.id"
              class="dropdown-item"
              :disabled="action.busy.value"
              data-test="tracking-manga-id"
              @click="setID(tr, '')"
            >
              <i class="bi bi-arrow-counterclockwise me-2" />{{
                t('tracking.use_id', { id: tr.id })
              }}
            </button>
          </DropMenu>
        </div>
        <div v-if="tr.remote_error" class="text-secondary" data-test="tracking-there">
          {{ t('tracking.there.error', { error: tr.remote_error }) }}
        </div>
        <div v-else-if="tr.remote" class="text-secondary" data-test="tracking-there">
          {{ there(tr.remote) }}
        </div>
        <button
          v-if="ahead(tr) && st.allows('POST /v1/history/mark')"
          class="btn btn-sm btn-outline-primary py-0 mt-1"
          :disabled="action.busy.value"
          data-test="tracking-mark-ahead"
          :title="
            t('tracking.mark_ahead_tip', { name: tr.name, n: ahead(tr), history: tr.suggestion })
          "
          @click="markAhead(tr)"
        >
          <i class="bi bi-check2-all me-1" />{{ t('tracking.mark_ahead', { n: ahead(tr) }) }}
        </button>
        <div v-if="tr.tracked && form[tr.tracker] && !form[tr.tracker]!.on" class="form-check mt-1">
          <input
            :id="`there-${tr.tracker}`"
            v-model="form[tr.tracker]!.there"
            class="form-check-input"
            type="checkbox"
            data-test="tracking-remove-there"
          />
          <label class="form-check-label" :for="`there-${tr.tracker}`">{{
            t('tracking.remove_there', { name: tr.name })
          }}</label>
        </div>
        <!-- the form slides open with the switch (and closed: it stays, out of reach) -->
        <div
          v-if="form[tr.tracker]"
          class="unfold"
          :class="{ folded: !form[tr.tracker]!.on }"
          :inert="!form[tr.tracker]!.on"
        >
          <div class="unfold-clip">
            <div class="row g-2 mt-1">
              <div class="col-6">
                <label class="form-label mb-0" :for="`status-${tr.tracker}`">{{
                  t('tracking.status_label')
                }}</label>
                <select
                  :id="`status-${tr.tracker}`"
                  v-model="form[tr.tracker]!.status"
                  class="form-select form-select-sm"
                  :title="t('tracking.status_tip')"
                >
                  <option value="" disabled>-</option>
                  <option v-for="s in tr.statuses ?? []" :key="s" :value="s">
                    {{ statusName(s) }}
                  </option>
                </select>
              </div>
              <div class="col-6">
                <label class="form-label mb-0" :for="`score-${tr.tracker}`">{{
                  t('tracking.score')
                }}</label>
                <select
                  :id="`score-${tr.tracker}`"
                  v-model.number="form[tr.tracker]!.score"
                  class="form-select form-select-sm"
                  :title="t('tracking.score_tip', { format: tr.score_format })"
                >
                  <option v-for="c in tr.scores ?? []" :key="c.raw" :value="c.raw">
                    {{ c.label }}
                  </option>
                </select>
              </div>
              <div v-for="d in dateFields(tr)" :key="d" class="col-6">
                <label class="form-label mb-0" :for="`${d}-${tr.tracker}`">{{
                  d === 'started' ? t('tracking.started') : t('tracking.finished')
                }}</label>
                <div class="input-group input-group-sm">
                  <input
                    :id="`${d}-${tr.tracker}`"
                    v-model="form[tr.tracker]![d]"
                    type="date"
                    class="form-control"
                    :max="new Date().toISOString().slice(0, 10)"
                    :title="
                      d === 'started' ? t('tracking.started_tip') : t('tracking.finished_tip')
                    "
                  />
                  <button
                    v-if="form[tr.tracker]![d]"
                    class="btn btn-outline-secondary"
                    type="button"
                    :data-test="`tracking-clear-${d}`"
                    :title="t('tracking.clear_tip', { name: tr.name })"
                    @click="form[tr.tracker]![d] = ''"
                  >
                    <i class="bi bi-x-lg" />
                  </button>
                </div>
              </div>
              <div class="col-6">
                <label class="form-label mb-0" :for="`read-${tr.tracker}`">{{
                  t('tracking.chapters_read')
                }}</label>
                <input
                  :id="`read-${tr.tracker}`"
                  v-model.number="form[tr.tracker]!.read"
                  type="number"
                  min="0"
                  class="form-control form-control-sm"
                  :placeholder="String(tr.suggestion)"
                  :title="t('tracking.read_tip', { n: tr.suggestion })"
                />
              </div>
              <div v-if="tr.has_private" class="col-6 d-flex align-items-end">
                <div class="form-check form-switch mb-1">
                  <input
                    :id="`private-${tr.tracker}`"
                    v-model="form[tr.tracker]!.private"
                    class="form-check-input"
                    type="checkbox"
                    role="switch"
                  />
                  <label class="form-check-label" :for="`private-${tr.tracker}`">{{
                    t('tracking.private')
                  }}</label>
                </div>
              </div>
            </div>
          </div>
        </div>
      </li>
    </ul>
    <MetadataPicker
      :open="!!pickFor"
      :title="
        t('tracking.picker_title', {
          name: pickFor?.name ?? '',
          title: title ?? t('tracking.the_manga')
        })
      "
      :query="title"
      :source="pickFor && codes[pickFor.tracker]"
      :sources="pickFor && [codes[pickFor.tracker]!]"
      @close="pickFor = undefined"
      @pick="picked"
    />
  </template>
</template>

<style scoped>
/* the title, both syncs and the switch on one line in the narrow column beside the cover */
.tracking-head {
  gap: 0.35rem;
}
.tracking-head :deep(.btn) {
  --bs-btn-padding-x: 0.4rem;
  --bs-btn-font-size: 0.8rem;
}
.tracking-head :deep(.small) {
  font-size: 0.8rem;
}
</style>

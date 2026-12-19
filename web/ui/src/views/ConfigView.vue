<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FilterBox from '@/components/FilterBox.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import TimeText from '@/components/TimeText.vue'
import { computed, reactive } from 'vue'
import client, { ok } from '@/api/client'
import type { ConfigChange, ConfigEntry } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { renameAll } from '@/composables/renames'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import { useConfirm } from '@/stores/confirm'
import ProviderToggleList from '@/components/ProviderToggleList.vue'
import { useProviders } from '@/stores/providers'
import GoToCard from '@/components/GoToCard.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import { useProfiles } from '@/stores/profiles'

const { t } = useI18n()

crumbs(() => [{ title: 'Config' }])
const profiles = useProfiles()
void profiles.load()
const st = useStatus()
const toasts = useToasts()
const { busy, run } = useAction()
const { data, loading, error, load } = useLoad(() => ok(client.GET('/v1/config')))
const history = useLoad(() =>
  ok(client.GET('/v1/config/history', { params: { query: { limit: 100 } } }))
)
// ?q= opens it filtered (a link to one setting)
const filter = useQueryRef('q')
// the edited values by key, as typed
const drafts = reactive<Record<string, string>>({})

// a provider's settings are its own section; a client key is the server machine's own mangal
function sectionOf(e: ConfigEntry): string {
  if (e.side === 'client') return "the server machine's terminal"
  return e.provider ? `providers.${e.provider}` : (e.key.split('.')[0] ?? '')
}

const sections = computed(() => {
  const by = new Map<string, ConfigEntry[]>()
  const q = filter.value.toLowerCase()
  for (const e of data.value ?? []) {
    if (q && !e.key.toLowerCase().includes(q) && !e.description.toLowerCase().includes(q)) continue
    const s = sectionOf(e)
    if (!by.has(s)) by.set(s, [])
    by.get(s)!.push(e)
  }
  return [...by.entries()].sort(([a], [b]) => a.localeCompare(b))
})

// the sections closed in this browser (all open by default, and without the storage)
const closedKey = 'mangal.config.closed'
function storedClosed(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(closedKey) ?? '[]')
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []
  } catch {
    return []
  }
}
const closed = reactive(new Set(storedClosed()))
function toggle(s: string) {
  if (!closed.delete(s)) closed.add(s)
  try {
    localStorage.setItem(closedKey, JSON.stringify([...closed]))
  } catch {
    // private mode: not remembered
  }
}

// the key inside its section (image_format under download), the full one on hover and copy
function shortKey(e: ConfigEntry, section: string): string {
  return e.key.startsWith(section + '.') ? e.key.slice(section.length + 1) : e.key
}

async function copyKey(key: string) {
  try {
    await navigator.clipboard.writeText(key)
    toasts.push('success', `copied ${key}`)
  } catch {
    // not over plain HTTP off localhost: the full key is the cell's title
    toasts.push('warning', `couldn't copy: ${key}`)
  }
}

function show(v: unknown): string {
  if (v === undefined || v === null || v === '') return '—'
  return typeof v === 'string' ? v : JSON.stringify(v)
}

function text(e: ConfigEntry): string {
  return e.key in drafts
    ? drafts[e.key]!
    : typeof e.value === 'string'
      ? e.value
      : JSON.stringify(e.value)
}

// only an admin changes the settings, everyone else sees them read only; a user setting is
// each user's own, changed by them
const canSet = computed(() => st.allows('PUT /v1/config/{key}'))
// a user setting needs its permission (config.UserSettings' Perm): read.history.* progress,
// which a read-only token hasn't, the others read
function canSetMine(e: ConfigEntry): boolean {
  return st.allows('PUT /v1/me/settings/{key}') && st.scopes.includes(e.key.startsWith('read.history.') ? 'progress' : 'read')
}
function editable(e: ConfigEntry): boolean {
  return !e.secret && !e.machine && (e.stored === 'user' ? canSetMine(e) : canSet.value)
}

// the time zone settings pick from the browser's zones; the user's own may be "device"
const zoneKeys = ['display.timezone', 'display.user_timezone']
// (the vitest config's lib lacks supportedValuesOf)
const zones: string[] = (Intl as { supportedValuesOf?: (key: string) => string[] }).supportedValuesOf?.('timeZone') ?? []

// an enum's value as listed (the file may have it in another case)
function enumValue(e: ConfigEntry): string {
  const v = String(e.value)
  return e.values?.find((x) => x.toLowerCase() === v.toLowerCase()) ?? v
}

function storedLabel(e: ConfigEntry): string {
  return e.stored === 'user' ? 'user' : e.stored === 'db' ? 'database' : 'mangal.toml'
}

const userTitle = 'a user setting: it applies to you only, each user has their own'

function sourceLabel(e: ConfigEntry): string {
  switch (e.source.kind) {
    case 'env':
    case 'flag':
      return `from ${e.source.name}`
    case 'run':
      return 'set for this run'
    case 'default':
      return 'default'
    case 'user':
      return 'yours'
  }
  return 'stored'
}

// the keys whose change may cut the browser off the server once it restarts
const lockout = [
  'serve.host',
  'serve.port',
  'serve.tls_cert',
  'serve.tls_key',
  'serve.auth',
  'serve.web'
]

async function save(e: ConfigEntry, value: unknown) {
  if (
    lockout.includes(e.key) &&
    !(await useConfirm().ask({ title: `Save ${e.key}?`, body: 'It changes how mangal serve is reached once it restarts: this page may not reach it afterwards.', verb: t('plan.verb.save'), danger: true }))
  )
    return
  const params = { path: { key: e.key } }
  const r = await run(() =>
    e.stored === 'user'
      ? ok(client.PUT('/v1/me/settings/{key}', { params, body: { value } }))
      : ok(client.PUT('/v1/config/{key}', { params, body: { value } }))
  )
  if (!r) return
  delete drafts[e.key]
  if (r.applies === 'restart')
    toasts.push('warning', `${e.key} saved: the server uses it once it restarts`)
  else if (r.applies === 'reload')
    toasts.push(
      'success',
      `${e.key} saved: it applies when the providers load again (a restart of the server)`
    )
  else toasts.push('success', `${e.key} saved`)
  await Promise.all([load(), history.load(), st.refresh(), zoneKeys.includes(e.key) && st.loadMe()])
  // the folders follow a new name template: what it renames (the Library's Rename too)
  if (e.key.startsWith('download.manga.name_template') && st.allows('POST /v1/library/rename')) renameAll()
}

function parse(e: ConfigEntry, s: string): unknown {
  if (e.kind === 'int') return Number(s)
  if (e.kind === 'map') return JSON.parse(s || '{}')
  if (e.kind === 'list') return JSON.parse(s || '[]')
  return s
}

async function saveDraft(e: ConfigEntry) {
  let value: unknown
  try {
    value = parse(e, drafts[e.key] ?? '')
  } catch {
    toasts.push('danger', `${e.key}: not a JSON object`)
    return
  }
  await save(e, value)
}

function changed(c?: string | null): string {
  return c == null ? 'default' : c
}

const canUndo = computed(() => st.allows('POST /v1/config/history/{id}/undo'))
async function undo(c: ConfigChange) {
  if (!(await useConfirm().ask({ title: `Undo change ${c.id} of ${c.key}?`, body: 'The setting goes back to the value it had before; the undo is a change of its own, in this history.', verb: t('plan.verb.undo') }))) return
  const r = await run(
    () => ok(client.POST('/v1/config/history/{id}/undo', { params: { path: { id: c.id } } })),
    (r) => `${r.key} set back (undo of change ${c.id})`
  )
  if (r) await Promise.all([load(), history.load(), st.refresh()])
}
</script>

<template>
  <p class="small text-secondary">
    Every setting of the server: <b>mangal.toml</b> ones are this server's machine,
    <b>database</b> ones are shared by every mangal using its data. Secrets are masked and set from
    the accounts or <code>mangal config set</code>. Only an admin changes them and sees the paths,
    network, security and log settings. <b>user</b> ones are yours: they apply to you only, and you
    change them.
  </p>
  <GoToCard :to="{ name: 'processing-profiles' }" title="Processing profiles" icon="bi-sliders" class="mb-3" data-test="profiles-card">
    <template #side>
      <span class="small text-secondary">{{ profiles.list.length }} · picked for a manga, a repack, a version, the server's default</span>
    </template>
  </GoToCard>
  <FilterBox v-model="filter" class="mb-3" fields="key, description" />
  <LoadState :loading="loading && !data" :error="error" />
  <section
    v-for="([s, entries], i) in sections"
    :key="s"
    class="card mb-4"
    :data-test="`section-${s}`"
  >
    <h6 class="card-header p-0 mb-0">
      <button
        type="button"
        class="btn w-100 d-flex align-items-baseline gap-2 text-start fw-semibold px-3 py-2 border-0 rounded-0"
        :aria-expanded="!closed.has(s)"
        :aria-controls="`config-section-${i}`"
        :data-test="`toggle-${s}`"
        @click="toggle(s)"
      >
        <i class="bi small" :class="closed.has(s) ? 'bi-chevron-right' : 'bi-chevron-down'" />
        <span class="mono">{{ s }}</span>
        <span class="small text-secondary fw-normal">{{ entries.length }}</span>
      </button>
    </h6>
    <table
      v-show="!closed.has(s)"
      :id="`config-section-${i}`"
      class="table table-sm table-striped small align-middle mb-0 config-keys"
    >
      <tbody>
        <tr v-for="e in entries" :key="e.key" :data-test="`key-${e.key}`">
          <td class="mono text-break ps-3" style="width: 25%" :title="e.key">
            <span data-test="short-key">{{ shortKey(e, s) }}</span>
            <button
              class="btn btn-link btn-sm p-0 ms-1 text-secondary"
              type="button"
              :title="`copy ${e.key}`"
              :aria-label="`copy ${e.key}`"
              :data-test="`copy-${e.key}`"
              @click="copyKey(e.key)"
            >
              <i class="bi bi-clipboard" />
            </button>
          </td>
          <td style="width: 30%">
            <ProviderToggleList v-if="e.provider_ids" :entry="e" :editable="editable(e)" @change="(ids) => save(e, ids).then(() => useProviders().reload())" />
            <ProcessingPicker
              v-else-if="e.key === 'download.process.profile' && editable(e)"
              :model-value="Number(e.value) ? { pick: 'profile', profile: Number(e.value) } : { pick: 'none' }"
              :choices="['none', 'profile']"
              global-only
              none-label="None: the keys below"
              id-prefix="cfg-profile"
              @update:model-value="(c) => c.pick !== 'custom' && save(e, c.profile ?? 0)"
            />
            <template v-else-if="editable(e)">
              <input
                v-if="e.kind === 'bool'"
                type="checkbox"
                class="form-check-input"
                :checked="e.value === true"
                :disabled="busy"
                :data-test="`edit-${e.key}`"
                @change="save(e, !e.value)"
              />
              <select
                v-else-if="e.values?.length"
                class="form-select form-select-sm"
                :value="enumValue(e)"
                :disabled="busy"
                @change="save(e, ($event.target as HTMLSelectElement).value)"
              >
                <option v-for="v in e.values" :key="v" :value="v">{{ v }}</option>
              </select>
              <div v-else class="input-group input-group-sm">
                <input
                  class="form-control form-control-sm mono"
                  :value="text(e)"
                  :list="zoneKeys.includes(e.key) ? `zones-${e.key}` : undefined"
                  :placeholder="zoneKeys.includes(e.key) ? (e.stored === 'user' ? 'search; empty: the server\'s' : 'search; empty: each device\'s own') : undefined"
                  :data-test="`edit-${e.key}`"
                  @input="drafts[e.key] = ($event.target as HTMLInputElement).value"
                  @keyup.enter="saveDraft(e)"
                />
                <datalist v-if="zoneKeys.includes(e.key)" :id="`zones-${e.key}`">
                  <option v-if="e.stored === 'user'" value="device">your device's own zone</option>
                  <option v-for="z in zones" :key="z" :value="z" />
                </datalist>
                <button
                  v-if="e.key in drafts"
                  class="btn btn-outline-primary"
                  :disabled="busy"
                  @click="saveDraft(e)"
                >
                  Save
                </button>
              </div>
            </template>
            <span v-else class="mono" :class="{ 'text-secondary': e.source.kind === 'default' }">{{
              show(e.value)
            }}</span>
          </td>
          <td class="text-secondary">
            {{ e.description }}
            <div class="mt-1">
              <span
                class="badge me-1"
                :class="e.stored === 'user' ? 'text-bg-primary' : 'text-bg-light border'"
                :title="e.stored === 'user' ? userTitle : `where it's stored`"
                :data-test="`stored-${e.key}`"
                >{{ storedLabel(e) }}</span
              >
              <span
                class="badge me-1"
                :class="
                  e.source.kind === 'env' || e.source.kind === 'flag'
                    ? 'text-bg-info'
                    : 'text-bg-light border'
                "
                title="where the server's value comes from"
                >{{ sourceLabel(e) }}</span
              >
              <span class="badge text-bg-dark me-1" title="when a change applies">{{
                e.applies
              }}</span>
              <span v-if="e.restart" class="badge text-bg-warning me-1">restart needed</span>
              <span
                v-if="e.risky"
                class="badge text-bg-danger me-1"
                title="weakens access: only an admin sees it"
                >admin</span
              >
              <button
                v-if="
                  editable(e) &&
                  (e.source.kind === 'file' ||
                    e.source.kind === 'db' ||
                    e.source.kind === 'user') &&
                  e.kind !== 'map' &&
                  e.kind !== 'list'
                "
                class="btn btn-link btn-sm p-0 ms-1"
                :disabled="busy"
                @click="save(e, e.default)"
              >
                reset to default
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </section>

  <h5 class="mt-4">History</h5>
  <p class="small text-secondary">
    The changes of the database settings, newest first (the mangal.toml ones have none). Undo sets a
    key back to its value before the change.
  </p>
  <LoadState :loading="history.loading.value && !history.data.value" :error="history.error.value" />
  <table v-if="history.data.value?.length" class="table table-sm small" data-test="history">
    <tbody>
      <tr v-for="c in history.data.value" :key="c.id">
        <td class="text-nowrap"><TimeText :at="c.at" mode="date" /></td>
        <td class="mono">{{ c.key }}</td>
        <td class="mono">{{ changed(c.old) }} → {{ changed(c.new) }}</td>
        <td class="text-secondary">{{ c.who }}</td>
        <td>
          <button
            v-if="canUndo"
            class="opens btn btn-outline-secondary btn-sm py-0"
            :disabled="busy"
            @click="undo(c)"
          >
            Undo
          </button>
        </td>
      </tr>
    </tbody>
  </table>
  <LoadState v-else :empty="!!history.data.value" empty-text="No changes yet." />
</template>

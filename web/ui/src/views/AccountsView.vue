<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import ExternalLink from '@/components/ExternalLink.vue'
import TimeText from '@/components/TimeText.vue'
import { computed, onUnmounted, ref } from 'vue'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import { useToasts } from '@/stores/toasts'
import LoadState from '@/components/LoadState.vue'
import FormModal from '@/components/FormModal.vue'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import type { APIClient, TrackerAccount } from '@/api/schemas'
import { useConfirm } from '@/stores/confirm'

const i18n = useI18n()

crumbs(() => [{ title: 'Accounts' }])
const st = useStatus()
const { busy, run } = useAction()

// your own trackers (your reads sync there); the server's accounts are an admin's
const mine = useLoad(() => (st.allows('GET /v1/me/accounts') ? ok(client.GET('/v1/me/accounts')) : Promise.resolve([] as TrackerAccount[])))
const server = useLoad(() => (st.allows('GET /v1/accounts') ? ok(client.GET('/v1/accounts')) : Promise.resolve([])))

type Source = 'anilist' | 'kitsu' | 'myanimelist'
// the login in progress: its tracker, the authorize url once started, what's typed
const loggingIn = ref<Source>()
const url = ref('')
const paste = ref('')
const name = ref('')
const password = ref('')

function open(t: TrackerAccount) {
  stopWaiting()
  loggingIn.value = t.source as Source
  url.value = paste.value = name.value = password.value = ''
}

function cancel() {
  stopWaiting()
  loggingIn.value = undefined
}

async function start() {
  const source = loggingIn.value!
  const r = await run(() => ok(client.POST('/v1/me/accounts/{source}/login', { params: { path: { source } }, body: {} })))
  if (r?.url) {
    url.value = r.url
    wait(source)
  }
}

// the started login ends by itself when the tracker comes back to the server (its redirect
// mode server): waited for (each wait answers within a while), the paste stays the fallback
let waiting: AbortController | undefined

function stopWaiting() {
  waiting?.abort()
  waiting = undefined
}

async function wait(source: Source) {
  stopWaiting()
  const ctl = (waiting = new AbortController())
  const still = () => !ctl.signal.aborted && loggingIn.value === source
  try {
    while (still()) {
      const r = await ok(client.POST('/v1/me/accounts/{source}/login', { params: { path: { source } }, body: { wait: true }, signal: ctl.signal }))
      if (r.waiting) continue
      if (!still()) return
      useToasts().push('success', `Logged in as ${r.account}`)
      loggingIn.value = undefined
      mine.load()
    }
  } catch (e) {
    if (!still()) return
    useToasts().push('danger', errorMessage(e), 8000)
    url.value = ''
  }
}

onUnmounted(stopWaiting)

async function finish() {
  // the paste's answer says how the login went
  stopWaiting()
  const source = loggingIn.value!
  const body = source === 'kitsu' ? { name: name.value.trim(), password: password.value } : { paste: paste.value.trim() }
  const r = await run(
    () => ok(client.POST('/v1/me/accounts/{source}/login', { params: { path: { source } }, body })),
    (r: { account?: string }) => `Logged in as ${r.account}`
  )
  password.value = ''
  if (r === undefined) return
  loggingIn.value = undefined
  mine.load()
}

async function logout(t: TrackerAccount) {
  if (!(await useConfirm().ask({ title: `Log out of ${t.name}?`, body: 'Your reads stop syncing there.', verb: i18n.t('plan.verb.log_out'), danger: true }))) return
  await run(() => ok(client.POST('/v1/me/accounts/{source}/logout', { params: { path: { source: t.source as Source } } })), `Logged out of ${t.name}`)
  mine.load()
}

// the server's API clients (an admin's): every user's AniList/MyAnimeList login goes through them
const clients = useLoad(() => (st.allows('GET /v1/accounts/clients') ? ok(client.GET('/v1/accounts/clients')) : Promise.resolve([] as APIClient[])))
type ClientSource = APIClient['source']
const editing = ref<ClientSource>()
const clientID = ref('')
const clientSecret = ref('')

function editClient(c: APIClient) {
  editing.value = c.source
  clientID.value = c.id ?? ''
  clientSecret.value = ''
}

async function saveClient(c: APIClient) {
  // an empty secret keeps the saved one (same id): it's never sent back to fill the field
  const body = { id: clientID.value.trim(), ...(clientSecret.value ? { secret: clientSecret.value.trim() } : {}) }
  const r = await run(() => ok(client.PUT('/v1/accounts/clients/{source}', { params: { path: { source: c.source } }, body })), `Saved the ${c.name} API client`)
  clientSecret.value = ''
  if (r === undefined) return
  editing.value = undefined
  clients.load()
  mine.load()
}

async function noSecret(c: APIClient) {
  if (!(await useConfirm().ask({ title: `Drop the ${c.name} client secret?`, body: 'It can\u2019t be shown again: setting it back means pasting it from the tracker.', verb: i18n.t('plan.verb.drop_it'), danger: true }))) return
  await run(() => ok(client.PUT('/v1/accounts/clients/{source}', { params: { path: { source: c.source } }, body: { id: c.id!, secret: '' } })), `Dropped the ${c.name} client secret`)
  clients.load()
}

async function removeClient(c: APIClient) {
  if (!(await useConfirm().ask({ title: `Remove the ${c.name} API client?`, body: 'New logins need one again (the logins made stay).', verb: i18n.t('plan.verb.remove'), danger: true }))) return
  await run(() => ok(client.DELETE('/v1/accounts/clients/{source}', { params: { path: { source: c.source } } })), `Removed the ${c.name} API client`)
  clients.load()
  mine.load()
}

async function setRedirect(c: APIClient, value: string) {
  await run(() => ok(client.PUT('/v1/config/{key}', { params: { path: { key: `metadata.${c.source}.redirect` } }, body: { value } })), `${c.name} logins: ${value}`)
  clients.load()
}

// the tracker being logged into, the client being edited
const tracker = computed(() => mine.data.value?.find((t) => t.source === loggingIn.value))
const editingClient = computed(() => clients.data.value?.find((c) => c.source === editing.value))

const pasteHint: Record<string, string> = {
  code: 'the code AniList shows (or the address the page ends on)',
  address: 'the address MyAnimeList sends you to (the page may not load: copy it from the address bar)'
}
</script>

<template>
  <section v-if="st.allows('GET /v1/me/accounts')" class="card mb-4" data-test="section-trackers">
    <h6 class="card-header mb-0">Your trackers</h6>
    <p class="small text-secondary px-3 pt-2 mb-2">Your reads sync to your own accounts (your read.history.anilist, .kitsu, .myanimelist settings say which, on Config).</p>
    <LoadState class="mx-3" :loading="mine.loading.value && !mine.data.value" :error="mine.error.value" />
    <table v-if="mine.data.value?.length" class="table table-sm table-striped mb-0" data-test="my-accounts">
      <thead><tr><th>Tracker</th><th>Account</th><th class="d-none d-md-table-cell">Expires</th><th /></tr></thead>
      <tbody>
          <tr v-for="t in mine.data.value" :key="t.source">
            <td>{{ t.name }}</td>
            <td>
              <template v-if="t.account">{{ t.account }}<span v-if="t.expired" class="text-danger small"> · expired, log in again</span></template>
              <span v-else class="text-secondary">not logged in</span>
              <div v-if="!t.ready" class="small text-secondary">needs the server's API client: an admin sets it<template v-if="st.allows('GET /v1/accounts/clients')"> below</template></div>
            </td>
            <td class="d-none d-md-table-cell small"><TimeText :at="t.expires" /></td>
            <td class="text-end text-nowrap">
              <button v-if="!t.account || t.expired" class="opens btn btn-sm btn-outline-primary py-0" :disabled="busy || !t.ready" :data-test="`login-${t.source}`" @click="open(t)">{{ t.expired ? 'Log in again' : 'Log in' }}</button>
              <button v-if="t.account" class="opens btn btn-sm btn-outline-secondary py-0 ms-1" :disabled="busy" @click="logout(t)">Log out</button>
            </td>
          </tr>
      </tbody>
    </table>
  </section>

  <section v-if="st.allows('GET /v1/accounts/clients')" class="card mb-4" data-test="section-clients">
    <h6 class="card-header mb-0">API clients</h6>
    <p class="small text-secondary px-3 pt-2 mb-2">
      Every user's AniList and MyAnimeList login goes through the server's API client: register your own at the tracker (none ships with mangal) and set it here. The client ID isn't secret, the
      secret is never shown again.
    </p>
    <LoadState class="mx-3" :loading="clients.loading.value && !clients.data.value" :error="clients.error.value" />
    <table v-if="clients.data.value?.length" class="table table-sm mb-0" data-test="api-clients">
      <thead><tr><th>Tracker</th><th>Client</th><th /></tr></thead>
      <tbody>
          <tr v-for="c in clients.data.value" :key="c.source">
            <td>{{ c.name }}</td>
            <td>
              <template v-if="c.configured">{{ c.id }}<span class="small text-secondary"> · {{ c.secret ? 'with a secret' : 'no secret' }}</span></template>
              <span v-else class="text-secondary">not set</span>
              <div class="small text-secondary">
                Register it at <ExternalLink class="py-0" :href="c.registerUrl">{{ c.registerUrl }}</ExternalLink> with the redirect URL <code>{{ c.redirectUrl }}</code>
              </div>
              <div v-if="c.redirect" class="small mt-1">
                Logins:
                <select
                  class="form-select form-select-sm d-inline-block w-auto"
                  :value="c.redirect"
                  :disabled="busy || !st.allows('PUT /v1/config/{key}')"
                  :data-test="`redirect-${c.source}`"
                  @change="setRedirect(c, ($event.target as HTMLSelectElement).value)"
                >
                  <option value="server">server: back to this server at serve.url, logins finish by themselves</option>
                  <option v-if="c.source === 'anilist'" value="pin">pin: AniList shows a code to paste</option>
                  <option value="local">local: back to mangal on the server's machine</option>
                </select>
                <span class="text-secondary"> (metadata.{{ c.source }}.redirect, server needs serve.url; one redirect URL per client)</span>
              </div>
            </td>
            <td class="text-end text-nowrap">
              <button v-if="st.allows('PUT /v1/accounts/clients/{source}')" class="opens btn btn-sm btn-outline-primary py-0" :disabled="busy" :data-test="`client-${c.source}`" @click="editClient(c)">{{ c.configured ? 'Change' : 'Set' }}</button>
              <button v-if="c.configured && c.secret && st.allows('PUT /v1/accounts/clients/{source}')" class="opens btn btn-sm btn-outline-secondary py-0 ms-1" :disabled="busy" @click="noSecret(c)">No secret</button>
              <button v-if="c.configured && st.allows('DELETE /v1/accounts/clients/{source}')" class="opens btn btn-sm btn-outline-danger py-0 ms-1" :disabled="busy" @click="removeClient(c)">Remove</button>
            </td>
          </tr>
      </tbody>
    </table>
  </section>

  <section v-if="st.allows('GET /v1/accounts')" class="card mb-4" data-test="section-server">
    <h6 class="card-header mb-0">The server's accounts</h6>
    <p class="small text-secondary px-3 pt-2 mb-2">As last checked (no request here). Logins happen in the TUI or the CLI (<code>mangal accounts</code>).<template v-if="st.allows('GET /v1/users')"> Who logs into mangal: <RouterLink :to="{ name: 'users' }">Users</RouterLink>.</template></p>
    <LoadState class="mx-3" :loading="server.loading.value && !server.data.value" :error="server.error.value" :empty="server.data.value && !server.data.value.length" empty-text="No accounts." />
    <table v-if="server.data.value?.length" class="table table-sm table-striped mb-0">
      <thead><tr><th>Service</th><th class="d-none d-sm-table-cell">Provider</th><th>User</th><th>Status</th><th class="d-none d-md-table-cell">Expires</th><th class="d-none d-md-table-cell">Checked</th></tr></thead>
      <tbody>
        <tr v-for="a in server.data.value" :key="a.service + (a.provider ?? '')">
          <td>{{ a.service }}</td>
          <td class="d-none d-sm-table-cell small">{{ a.provider }}</td>
          <td>{{ a.user }}</td>
          <td>
            {{ a.status }}<span v-if="a.error" class="text-danger small"> · {{ a.error }}</span>
            <div v-for="d in a.details ?? []" :key="d" class="small text-secondary">{{ d }}</div>
          </td>
          <td class="d-none d-md-table-cell small"><TimeText :at="a.expires" /></td>
          <td class="d-none d-md-table-cell small"><TimeText :at="a.checked" /></td>
        </tr>
      </tbody>
    </table>
  </section>

  <FormModal
    :title="`Log in to ${tracker?.name ?? ''}`"
    :open="!!loggingIn"
    submit-text="Log in"
    :disabled="busy || (loggingIn === 'kitsu' ? !name.trim() || !password : !paste.trim())"
    data-test="tracker-login"
    @close="cancel"
    @submit="finish"
  >
    <template v-if="loggingIn === 'kitsu'">
      <input v-model="name" class="form-control form-control-sm mb-2" placeholder="Kitsu email or name" autocomplete="username" />
      <input v-model="password" type="password" class="form-control form-control-sm" placeholder="password (not kept)" autocomplete="current-password" />
    </template>
    <button v-else-if="!url" type="button" class="btn btn-sm btn-primary" :disabled="busy" data-test="login-start" @click="start">Get the login link</button>
    <template v-else>
      <p class="small mb-2">
        1. <ExternalLink class="py-0" :href="url" data-test="login-page">Open the login page</ExternalLink> and allow mangal: when it comes back to this server, this ends by itself. 2. Else paste
        {{ tracker?.login === 'code' ? pasteHint.code : pasteHint.address }}:
      </p>
      <input v-model="paste" class="form-control form-control-sm" autocomplete="off" spellcheck="false" data-test="login-paste" />
    </template>
  </FormModal>

  <FormModal :title="`The ${editingClient?.name ?? ''} API client`" :open="!!editingClient" submit-text="Save" :disabled="!clientID.trim()" :busy="busy" data-test="client-form" @close="editing = undefined" @submit="editingClient && saveClient(editingClient)">
    <label class="form-label small mb-0">Client ID</label>
    <input v-model="clientID" class="form-control form-control-sm mb-2" autocomplete="off" spellcheck="false" data-test="client-id" />
    <label class="form-label small mb-0">Client secret</label>
    <input
      v-model="clientSecret"
      type="password"
      class="form-control form-control-sm"
      :placeholder="editingClient?.secret && clientID.trim() === editingClient.id ? 'empty keeps the saved one' : 'optional'"
      autocomplete="new-password"
      data-test="client-secret"
    />
  </FormModal>
</template>

<style scoped>
/* the tables run edge to edge in their card: their first and last cells line up with the header */
.card > .table th:first-child,
.card > .table td:first-child {
  padding-left: 1rem;
}
.card > .table th:last-child,
.card > .table td:last-child {
  padding-right: 1rem;
}
</style>

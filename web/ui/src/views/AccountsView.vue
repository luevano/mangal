<script setup lang="ts">
import ReadersPanel from '@/components/ReadersPanel.vue'
import TrackerReadsPanel from '@/components/TrackerReadsPanel.vue'
import SidePanes, { type Pane } from '@/components/SidePanes.vue'
import UsersAndTokens from '@/components/UsersAndTokens.vue'
import { useI18n } from 'vue-i18n'
import ExternalLink from '@/components/ExternalLink.vue'
import ProviderName from '@/components/ProviderName.vue'
import ServiceName from '@/components/ServiceName.vue'
import SiteIcon from '@/components/SiteIcon.vue'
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
import { tCode } from '@/i18n'

const i18n = useI18n()
const { t } = i18n
// a command, not words
const accountsCommand = 'mangal accounts'

crumbs(() => [{ title: t('accounts.title') }])
const st = useStatus()
// the page's parts (SidePanes), the ones this login may see: the trackers, the server's
// clients and accounts, the users (an admin's) and the API tokens (an admin's, else yours)
const panes = computed(() =>
  (
    [
      st.allows('GET /v1/me/accounts') && {
        id: 'trackers',
        icon: 'bi-person-check',
        title: t('accounts.trackers.title')
      },
      st.allows('GET /v1/me/readers') && {
        id: 'readers',
        icon: 'bi-book',
        title: t('readers.title')
      },
      st.allows('GET /v1/accounts/clients') && {
        id: 'clients',
        icon: 'bi-key',
        title: t('accounts.clients.title')
      },
      st.allows('GET /v1/accounts') && {
        id: 'server',
        icon: 'bi-hdd-network',
        title: t('accounts.server.title')
      },
      st.allows('GET /v1/users') && {
        id: 'users',
        icon: 'bi-people',
        title: t('users.title')
      },
      st.allows('GET /v1/tokens') && {
        id: 'tokens',
        icon: 'bi-key-fill',
        title: st.allows('GET /v1/users') ? t('users.tokens.title') : t('users.tokens.yours')
      }
    ] as (Pane | false)[]
  ).filter((p): p is Pane => !!p)
)
const { busy, run } = useAction()

// your own trackers (your reads sync there); the server's accounts are an admin's
const mine = useLoad(() =>
  st.allows('GET /v1/me/accounts')
    ? ok(client.GET('/v1/me/accounts'))
    : Promise.resolve([] as TrackerAccount[])
)
const server = useLoad(() =>
  st.allows('GET /v1/accounts') ? ok(client.GET('/v1/accounts')) : Promise.resolve([])
)

type Source = 'anilist' | 'kitsu' | 'myanimelist' | 'mangaupdates'
// the trackers that log in with a name and password
const byPassword = computed(() => loggingIn.value === 'kitsu' || loggingIn.value === 'mangaupdates')
// the login in progress: its tracker, the authorize url once started, what's typed
const loggingIn = ref<Source>()
const url = ref('')
const paste = ref('')
const name = ref('')
const password = ref('')

function open(tr: TrackerAccount) {
  stopWaiting()
  loggingIn.value = tr.source as Source
  url.value = paste.value = name.value = password.value = ''
}

function cancel() {
  stopWaiting()
  loggingIn.value = undefined
}

async function start() {
  const source = loggingIn.value!
  const r = await run(() =>
    ok(client.POST('/v1/me/accounts/{source}/login', { params: { path: { source } }, body: {} }))
  )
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
      const r = await ok(
        client.POST('/v1/me/accounts/{source}/login', {
          params: { path: { source } },
          body: { wait: true },
          signal: ctl.signal
        })
      )
      if (r.waiting) continue
      if (!still()) return
      useToasts().push('success', t('accounts.logged_in', { account: r.account ?? '' }))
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
  const body = byPassword.value
    ? { name: name.value.trim(), password: password.value }
    : { paste: paste.value.trim() }
  const r = await run(
    () => ok(client.POST('/v1/me/accounts/{source}/login', { params: { path: { source } }, body })),
    (r: { account?: string }) => t('accounts.logged_in', { account: r.account ?? '' })
  )
  password.value = ''
  if (r === undefined) return
  loggingIn.value = undefined
  mine.load()
}

async function logout(tr: TrackerAccount) {
  if (
    !(await useConfirm().ask({
      title: t('accounts.logout.title', { name: tr.name }),
      body: t('accounts.logout.body'),
      verb: t('plan.verb.log_out'),
      danger: true
    }))
  )
    return
  await run(
    () =>
      ok(
        client.POST('/v1/me/accounts/{source}/logout', {
          params: { path: { source: tr.source as Source } }
        })
      ),
    t('accounts.logged_out', { name: tr.name })
  )
  mine.load()
}

// the server's API clients (an admin's): every user's AniList/MyAnimeList login goes through them
const clients = useLoad(() =>
  st.allows('GET /v1/accounts/clients')
    ? ok(client.GET('/v1/accounts/clients'))
    : Promise.resolve([] as APIClient[])
)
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
  const body = {
    id: clientID.value.trim(),
    ...(clientSecret.value ? { secret: clientSecret.value.trim() } : {})
  }
  const r = await run(
    () =>
      ok(
        client.PUT('/v1/accounts/clients/{source}', {
          params: { path: { source: c.source } },
          body
        })
      ),
    t('accounts.client.saved', { name: c.name })
  )
  clientSecret.value = ''
  if (r === undefined) return
  editing.value = undefined
  clients.load()
  mine.load()
}

async function noSecret(c: APIClient) {
  if (
    !(await useConfirm().ask({
      title: t('accounts.client.no_secret_title', { name: c.name }),
      body: t('accounts.client.no_secret_body'),
      verb: t('plan.verb.drop_it'),
      danger: true
    }))
  )
    return
  await run(
    () =>
      ok(
        client.PUT('/v1/accounts/clients/{source}', {
          params: { path: { source: c.source } },
          body: { id: c.id!, secret: '' }
        })
      ),
    t('accounts.client.no_secret_done', { name: c.name })
  )
  clients.load()
}

async function removeClient(c: APIClient) {
  if (
    !(await useConfirm().ask({
      title: t('accounts.client.remove_title', { name: c.name }),
      body: t('accounts.client.remove_body'),
      verb: t('plan.verb.remove'),
      danger: true
    }))
  )
    return
  await run(
    () =>
      ok(
        client.DELETE('/v1/accounts/clients/{source}', { params: { path: { source: c.source } } })
      ),
    t('accounts.client.removed', { name: c.name })
  )
  clients.load()
  mine.load()
}

async function setRedirect(c: APIClient, value: string) {
  await run(
    () =>
      ok(
        client.PUT('/v1/config/{key}', {
          params: { path: { key: `metadata.${c.source}.redirect` } },
          body: { value }
        })
      ),
    t('accounts.client.redirect_set', { name: c.name, value })
  )
  clients.load()
}

// the tracker being logged into, the client being edited
const tracker = computed(() => mine.data.value?.find((t) => t.source === loggingIn.value))
const editingClient = computed(() => clients.data.value?.find((c) => c.source === editing.value))

const pasteHint = computed(() =>
  t(tracker.value?.login === 'code' ? 'accounts.paste_hint.code' : 'accounts.paste_hint.address')
)
// details naming a key of the TUI's accounts page: nothing to press here
const TUI_KEYS = new Set<string | undefined>(
  ['sets_webhook', 'logs_in_again', 'sets_client_id'].map((k) => `accounts.detail.${k}`)
)
</script>

<template>
  <SidePanes :panes="panes" :label="t('accounts.parts')">
    <template #trackers>
      <section class="card mb-4" data-test="section-trackers">
        <p class="small text-secondary px-3 pt-2 mb-2">{{ t('accounts.trackers.intro') }}</p>
        <LoadState
          class="mx-3"
          :loading="mine.loading.value && !mine.data.value"
          :error="mine.error.value"
        />
        <table
          v-if="mine.data.value?.length"
          class="table table-sm table-striped mb-0"
          data-test="my-accounts"
        >
          <thead>
            <tr>
              <th>{{ t('accounts.trackers.col.tracker') }}</th>
              <th>{{ t('accounts.trackers.col.account') }}</th>
              <th class="d-none d-md-table-cell">{{ t('accounts.trackers.col.expires') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr v-for="tr in mine.data.value" :key="tr.source">
              <td class="text-nowrap">
                <SiteIcon :source="tr.source" class="me-1" />{{ tr.name }}
              </td>
              <td>
                <template v-if="tr.account"
                  >{{ tr.account
                  }}<span v-if="tr.expired" class="text-danger small">{{
                    t('accounts.trackers.expired')
                  }}</span></template
                >
                <span v-else class="text-secondary">{{
                  t('accounts.trackers.not_logged_in')
                }}</span>
                <div v-if="!tr.ready" class="small text-secondary">
                  {{
                    t(
                      st.allows('GET /v1/accounts/clients')
                        ? 'accounts.trackers.needs_client_below'
                        : 'accounts.trackers.needs_client'
                    )
                  }}
                </div>
              </td>
              <td class="d-none d-md-table-cell small"><TimeText :at="tr.expires" /></td>
              <td class="text-end text-nowrap">
                <button
                  v-if="!tr.account || tr.expired"
                  class="opens btn btn-sm btn-outline-primary py-0"
                  :disabled="busy || !tr.ready"
                  :data-test="`login-${tr.source}`"
                  @click="open(tr)"
                >
                  {{
                    tr.expired ? t('accounts.trackers.log_in_again') : t('accounts.trackers.log_in')
                  }}
                </button>
                <button
                  v-if="tr.account"
                  class="opens btn btn-sm btn-outline-secondary py-0 ms-1"
                  :disabled="busy"
                  @click="logout(tr)"
                >
                  {{ t('accounts.trackers.log_out') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </section>
      <TrackerReadsPanel />
    </template>

    <template #readers><ReadersPanel /></template>
    <template #clients>
      <section class="card mb-4" data-test="section-clients">
        <p class="small text-secondary px-3 pt-2 mb-2">{{ t('accounts.clients.intro') }}</p>
        <LoadState
          class="mx-3"
          :loading="clients.loading.value && !clients.data.value"
          :error="clients.error.value"
        />
        <table
          v-if="clients.data.value?.length"
          class="table table-sm mb-0"
          data-test="api-clients"
        >
          <thead>
            <tr>
              <th>{{ t('accounts.clients.col.tracker') }}</th>
              <th>{{ t('accounts.clients.col.client') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in clients.data.value" :key="c.source">
              <td class="text-nowrap"><SiteIcon :source="c.source" class="me-1" />{{ c.name }}</td>
              <td>
                <template v-if="c.configured"
                  >{{ c.id
                  }}<span class="small text-secondary">
                    ·
                    {{
                      c.secret ? t('accounts.clients.with_secret') : t('accounts.clients.no_secret')
                    }}</span
                  ></template
                >
                <span v-else class="text-secondary">{{ t('accounts.clients.not_set') }}</span>
                <i18n-t
                  keypath="accounts.clients.register"
                  tag="div"
                  class="small text-secondary"
                  scope="global"
                >
                  <template #url
                    ><ExternalLink class="py-0" :href="c.registerUrl">{{
                      c.registerUrl
                    }}</ExternalLink></template
                  >
                  <template #redirect
                    ><code>{{ c.redirectUrl }}</code></template
                  >
                </i18n-t>
                <div v-if="c.redirect" class="small mt-1">
                  {{ t('accounts.clients.logins') }}
                  <select
                    class="form-select form-select-sm d-inline-block w-auto"
                    :value="c.redirect"
                    :disabled="busy || !st.allows('PUT /v1/config/{key}')"
                    :data-test="`redirect-${c.source}`"
                    @change="setRedirect(c, ($event.target as HTMLSelectElement).value)"
                  >
                    <option value="server">{{ t('accounts.clients.redirect.server') }}</option>
                    <option v-if="c.source === 'anilist'" value="pin">
                      {{ t('accounts.clients.redirect.pin') }}
                    </option>
                    <option value="local">{{ t('accounts.clients.redirect.local') }}</option>
                  </select>
                  <span class="text-secondary">{{
                    ' ' +
                    t('accounts.clients.redirect_note', { key: `metadata.${c.source}.redirect` })
                  }}</span>
                </div>
              </td>
              <td class="text-end text-nowrap">
                <button
                  v-if="st.allows('PUT /v1/accounts/clients/{source}')"
                  class="opens btn btn-sm btn-outline-primary py-0"
                  :disabled="busy"
                  :data-test="`client-${c.source}`"
                  @click="editClient(c)"
                >
                  {{ c.configured ? t('accounts.clients.change') : t('accounts.clients.set') }}
                </button>
                <button
                  v-if="c.configured && c.secret && st.allows('PUT /v1/accounts/clients/{source}')"
                  class="opens btn btn-sm btn-outline-secondary py-0 ms-1"
                  :disabled="busy"
                  @click="noSecret(c)"
                >
                  {{ t('accounts.clients.no_secret_button') }}
                </button>
                <button
                  v-if="c.configured && st.allows('DELETE /v1/accounts/clients/{source}')"
                  class="opens btn btn-sm btn-outline-danger py-0 ms-1"
                  :disabled="busy"
                  @click="removeClient(c)"
                >
                  {{ t('accounts.clients.remove') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>

    <template #server>
      <section class="card mb-4" data-test="section-server">
        <p class="small text-secondary px-3 pt-2 mb-2">
          <i18n-t keypath="accounts.server.intro" scope="global"
            ><template #command
              ><code>{{ accountsCommand }}</code></template
            ></i18n-t
          >
        </p>
        <LoadState
          class="mx-3"
          :loading="server.loading.value && !server.data.value"
          :error="server.error.value"
          :empty="server.data.value && !server.data.value.length"
          :empty-text="t('accounts.server.none')"
        />
        <table v-if="server.data.value?.length" class="table table-sm table-striped mb-0">
          <thead>
            <tr>
              <th>{{ t('accounts.server.col.service') }}</th>
              <th class="d-none d-sm-table-cell">{{ t('common.provider') }}</th>
              <th>{{ t('accounts.server.col.user') }}</th>
              <th>{{ t('accounts.server.col.status') }}</th>
              <th class="d-none d-md-table-cell">{{ t('accounts.server.col.expires') }}</th>
              <th class="d-none d-md-table-cell">{{ t('accounts.server.col.checked') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="a in server.data.value" :key="a.service + (a.provider ?? '')">
              <td><ServiceName :name="a.service" :provider="a.provider" /></td>
              <td class="d-none d-sm-table-cell small">
                <ProviderName v-if="a.provider" :id="a.provider" />
              </td>
              <td>{{ a.user }}</td>
              <td>
                {{ tCode(a.status_code, undefined, a.status)
                }}<span v-if="a.error" class="text-danger small"> · {{ a.error }}</span>
                <template v-for="(d, i) in a.details ?? []" :key="d">
                  <div v-if="!TUI_KEYS.has(a.detail_codes?.[i]?.code)" class="small text-secondary">
                    {{ tCode(a.detail_codes?.[i]?.code, a.detail_codes?.[i]?.args, d) }}
                  </div>
                </template>
              </td>
              <td class="d-none d-md-table-cell small"><TimeText :at="a.expires" /></td>
              <td class="d-none d-md-table-cell small"><TimeText :at="a.checked" /></td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>
    <template #users><UsersAndTokens pane="users" /></template>
    <template #tokens><UsersAndTokens pane="tokens" /></template>
  </SidePanes>

  <FormModal
    :title="t('accounts.login.title', { name: tracker?.name ?? '' })"
    :open="!!loggingIn"
    :submit-text="t('accounts.login.submit')"
    :disabled="busy || (byPassword ? !name.trim() || !password : !paste.trim())"
    data-test="tracker-login"
    @close="cancel"
    @submit="finish"
  >
    <template v-if="byPassword">
      <input
        v-model="name"
        class="form-control form-control-sm mb-2"
        :placeholder="t(`accounts.login.${loggingIn}_name`)"
        autocomplete="username"
      />
      <input
        v-model="password"
        type="password"
        class="form-control form-control-sm"
        :placeholder="t('accounts.login.password')"
        autocomplete="current-password"
      />
    </template>
    <button
      v-else-if="!url"
      type="button"
      class="btn btn-sm btn-primary"
      :disabled="busy"
      data-test="login-start"
      @click="start"
    >
      {{ t('accounts.login.get_link') }}
    </button>
    <template v-else>
      <i18n-t keypath="accounts.login.steps" tag="p" class="small mb-2" scope="global">
        <template #open
          ><ExternalLink class="py-0" :href="url" data-test="login-page">{{
            t('accounts.login.open_page')
          }}</ExternalLink></template
        >
        <template #what>{{ pasteHint }}</template>
      </i18n-t>
      <input
        v-model="paste"
        class="form-control form-control-sm"
        autocomplete="off"
        spellcheck="false"
        data-test="login-paste"
      />
    </template>
  </FormModal>

  <FormModal
    :title="t('accounts.client_form.title', { name: editingClient?.name ?? '' })"
    :open="!!editingClient"
    :submit-text="t('plan.verb.save')"
    :disabled="!clientID.trim()"
    :busy="busy"
    data-test="client-form"
    @close="editing = undefined"
    @submit="editingClient && saveClient(editingClient)"
  >
    <label class="form-label small mb-0">{{ t('accounts.client_form.client_id') }}</label>
    <input
      v-model="clientID"
      class="form-control form-control-sm mb-2"
      autocomplete="off"
      spellcheck="false"
      data-test="client-id"
    />
    <label class="form-label small mb-0">{{ t('accounts.client_form.secret') }}</label>
    <input
      v-model="clientSecret"
      type="password"
      class="form-control form-control-sm"
      :placeholder="
        editingClient?.secret && clientID.trim() === editingClient.id
          ? t('accounts.client_form.keeps_saved')
          : t('accounts.client_form.optional')
      "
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

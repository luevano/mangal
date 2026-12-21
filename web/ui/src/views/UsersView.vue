<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TimeText from '@/components/TimeText.vue'
import { computed, ref } from 'vue'
import client, { ok } from '@/api/client'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import SidePanes, { type Pane } from '@/components/SidePanes.vue'
import SortTh from '@/components/SortTh.vue'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { useAction } from '@/composables/useAction'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import type { User, Token } from '@/api/schemas'
import { useConfirm } from '@/stores/confirm'
import { useProfiles } from '@/stores/profiles'

const { t } = useI18n()

crumbs(() => [{ title: t('users.title') }])
const st = useStatus()
const { busy, run } = useAction()
// what each permission and role allows (the server's words)
const permissions = useLoad(() => ok(client.GET('/v1/permissions')))
const roles = computed(() => permissions.data.value?.roles ?? [])

// the users are an admin's; the tokens permission alone shows your own tokens
const isAdmin = computed(() => st.allows('GET /v1/users'))
// the page's parts (SidePanes): the users (an admin's), the tokens, and Accounts beside it
const panes = computed(() =>
  (
    [
      isAdmin.value && {
        id: 'users',
        icon: 'bi-people',
        title: t('users.title'),
        side: users.data.value?.length
      },
      {
        id: 'tokens',
        icon: 'bi-key',
        title: isAdmin.value ? t('users.tokens.title') : t('users.tokens.yours'),
        side: tokens.data.value?.length
      },
      st.allows('GET /v1/me/accounts') && {
        id: 'accounts',
        icon: 'bi-person-badge',
        title: t('nav.accounts'),
        to: { name: 'accounts' }
      }
    ] as (Pane | false)[]
  ).filter((p): p is Pane => !!p)
)
const users = useLoad(() =>
  isAdmin.value ? ok(client.GET('/v1/users')) : Promise.resolve([] as User[])
)
const tokens = useLoad(() => ok(client.GET('/v1/tokens')))
const userTable = useTable(
  users.data,
  {
    name: { sort: (u) => u.name },
    role: { sort: (u) => u.role, filter: (u) => u.role },
    login: { sort: (u) => u.last_login }
  },
  'users.',
  false,
  'name'
)
const tokenTable = useTable(
  tokens.data,
  {
    name: { sort: (t) => t.name },
    role: { sort: (t) => t.role, filter: (t) => t.role },
    made: { sort: (t) => t.created },
    used: { sort: (t) => t.last_used }
  },
  'tokens.',
  false,
  'name'
)
const admins = computed(() => (users.data.value ?? []).filter((u) => u.admin).length)

// always are the permissions a token or a user can't go without: a user always has progress
const always = computed(() => (form.value === 'token' ? ['read'] : ['read', 'progress']))

// withImplied adds what the permissions imply, and the always ones
function withImplied(list: string[]): string[] {
  const out = new Set(list.length ? [...always.value, ...list] : [])
  let grew = true
  while (grew) {
    grew = false
    for (const p of permissions.data.value?.permissions ?? []) {
      if (!out.has(p.name)) continue
      for (const i of p.implies ?? []) {
        if (!out.has(i)) {
          out.add(i)
          grew = true
        }
      }
    }
  }
  return (permissions.data.value?.permissions ?? []).map((p) => p.name).filter((n) => out.has(n))
}

// roleOf is the role the permissions match ("custom" else), the tokens permission aside
function roleOf(list: string[]): string {
  const want = withImplied(list.filter((p) => p !== 'tokens' || list.includes('admin'))).join(',')
  return roles.value.find((r) => withImplied(r.perms).join(',') === want)?.name ?? 'custom'
}

const showAll = ref(false)
const role = computed(() => roleOf(perms.value))
const canTokens = computed({
  get: () => perms.value.includes('tokens'),
  set: (on: boolean) => {
    perms.value = on
      ? withImplied([...perms.value, 'tokens'])
      : perms.value.filter((p) => p !== 'tokens')
  }
})

function pickRole(name: string) {
  const r = roles.value.find((r) => r.name === name)
  if (!r) return
  perms.value = withImplied(canTokens.value && name !== 'admin' ? [...r.perms, 'tokens'] : r.perms)
}

function togglePerm(name: string, on: boolean) {
  perms.value = withImplied(on ? [...perms.value, name] : perms.value.filter((p) => p !== name))
}

// the open form: add a user, a user's permissions or password, add a token
type Form = 'add' | 'perms' | 'password' | 'token' | 'rename'
const form = ref<Form>()
const target = ref<User>()
const name = ref('')
const password = ref('')
const perms = ref<string[]>([])
const secret = ref<{ name: string; secret: string }>()

function open(f: Form, u?: User) {
  form.value = f
  target.value = u
  name.value = ''
  password.value = ''
  showAll.value = false
  if (f === 'rename' && u) name.value = u.name
  perms.value = f === 'perms' && u ? [...u.perms] : f === 'token' ? ['read'] : []
  // a new user: a reader, the first one an admin
  if (f === 'add') pickRole(users.data.value?.length ? 'reader' : 'admin')
}

function close() {
  form.value = undefined
  password.value = ''
}

const valid = computed(() => {
  switch (form.value) {
    case 'add':
      return name.value.trim() !== '' && password.value.length >= 8
    case 'password':
      return password.value.length >= 8
    case 'perms':
      return perms.value.length > 0
    case 'token':
      return name.value.trim() !== ''
    case 'rename':
      return name.value.trim() !== '' && name.value.trim() !== target.value?.name
  }
  return false
})

const titles = computed<Record<Form, string>>(() => ({
  add: t('users.add'),
  perms: t('users.permissions'),
  password: t('users.new_password'),
  token: t('users.tokens.form_title'),
  rename: t('users.rename')
}))

async function submit() {
  const f = form.value
  const u = target.value
  let r: unknown
  switch (f) {
    case 'add':
      r = await run(
        () =>
          ok(
            client.POST('/v1/users', {
              body: {
                name: name.value.trim(),
                password: password.value,
                perms: perms.value.length ? perms.value : undefined
              }
            })
          ),
        (u: User) => t('users.added', { name: u.name, role: u.role })
      )
      break
    case 'perms':
      r = await run(
        () =>
          ok(
            client.PATCH('/v1/users/{name}', {
              params: { path: { name: u!.name } },
              body: { perms: perms.value }
            })
          ),
        t('users.perms_changed', { name: u!.name })
      )
      break
    case 'rename':
      r = await run(
        () =>
          ok(
            client.PATCH('/v1/users/{name}', {
              params: { path: { name: u!.name } },
              body: { name: name.value.trim() }
            })
          ),
        t('users.renamed', { name: u!.name, to: name.value.trim() })
      )
      break
    case 'password':
      r = await run(
        () =>
          ok(
            client.PATCH('/v1/users/{name}', {
              params: { path: { name: u!.name } },
              body: { password: password.value }
            })
          ),
        t('users.password_changed', { name: u!.name })
      )
      break
    case 'token': {
      const made = await run(() =>
        ok(client.POST('/v1/tokens', { body: { name: name.value.trim(), scopes: perms.value } }))
      )
      if (made) secret.value = { name: made.token.name, secret: made.secret }
      r = made
      break
    }
  }
  if (r === undefined) return
  close()
  users.load()
  tokens.load()
  // my own name, password or permissions: this login ended
  if (u && u.name === st.me?.name && (f === 'password' || f === 'perms' || f === 'rename'))
    st.loadMe()
}

// beLocal makes mangal on the server's machine (its TUI, CLI) this user
async function beLocal(u: User) {
  if (
    !(await useConfirm().ask({
      title: t('users.be_local.title', { name: u.name }),
      body: t('users.be_local.body', { name: u.name }),
      verb: t('users.be_local.verb', { name: u.name })
    }))
  )
    return
  await run(
    () =>
      ok(
        client.PATCH('/v1/users/{name}', {
          params: { path: { name: u.name } },
          body: { local: true }
        })
      ),
    t('users.be_local.done', { name: u.name })
  )
  users.load()
}

async function endLogins(u: User) {
  if (
    (await run(
      () => ok(client.POST('/v1/users/{name}/logout', { params: { path: { name: u.name } } })),
      t('users.logins_ended', { name: u.name })
    )) === undefined
  )
    return
  if (u.name === st.me?.name) st.loadMe()
}

// their processing profiles stay, without an owner (the profiles: an admin sees everyone's)
const profiles = useProfiles()
async function removeUser(u: User) {
  await profiles.reload()
  const kept = profiles.list.filter(
    (p) => !p.global && !p.ownerless && p.owner?.toLowerCase() === u.name.toLowerCase()
  ).length
  const body = kept ? t('users.remove.profiles_kept', kept) : undefined
  if (
    !(await useConfirm().ask({
      title: t('users.remove.title', { name: u.name }),
      body,
      verb: t('plan.verb.remove'),
      danger: true
    }))
  )
    return
  await run(
    () => ok(client.DELETE('/v1/users/{name}', { params: { path: { name: u.name } } })),
    t('users.remove.done', { name: u.name })
  )
  if (kept) void profiles.reload()
  users.load()
}

async function removeToken(k: Token) {
  if (
    !(await useConfirm().ask({
      title: t('users.tokens.remove.title', { name: k.name }),
      body: t('users.tokens.remove.body'),
      verb: t('plan.verb.remove'),
      danger: true
    }))
  )
    return
  await run(
    () => ok(client.DELETE('/v1/tokens/{name}', { params: { path: { name: k.name } } })),
    t('users.tokens.remove.done', { name: k.name })
  )
  tokens.load()
}

async function copySecret() {
  if (!secret.value) return
  try {
    await navigator.clipboard.writeText(secret.value.secret)
  } catch {
    // not over plain HTTP off localhost: select it by hand
  }
}
</script>

<template>
  <SidePanes :panes="panes" :label="t('accounts.parts')">
    <template v-if="isAdmin" #users>
      <i18n-t keypath="users.intro" tag="p" class="small text-secondary" scope="global">
        <template #command><code>mangal user</code></template>
      </i18n-t>
      <div class="mb-2">
        <button class="opens btn btn-sm btn-primary" data-test="user-add" @click="open('add')">
          {{ t('users.add') }}
        </button>
      </div>
      <LoadState
        :loading="users.loading.value && !users.data.value"
        :error="users.error.value"
        :empty="users.data.value && !users.data.value.length"
        :empty-text="t('users.none')"
      />
      <div v-if="users.data.value?.length" class="table-responsive">
        <table class="table table-sm" data-test="users-table">
          <thead>
            <tr>
              <SortTh :t="userTable" col="name">{{ t('users.column.name') }}</SortTh
              ><SortTh :t="userTable" col="role">{{ t('users.column.role') }}</SortTh
              ><SortTh :t="userTable" col="login" class="d-none d-md-table-cell">{{
                t('users.column.last_login')
              }}</SortTh>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in userTable.rows.value" :key="u.name">
              <td>
                {{ u.name
                }}<span v-if="u.name === st.me?.name" class="badge text-bg-secondary ms-1">{{
                  t('users.you')
                }}</span>
                <span
                  v-if="!u.password"
                  class="badge text-bg-warning ms-1"
                  :title="t('users.no_password_tip')"
                  >{{ t('users.no_password') }}</span
                >
                <span
                  v-if="u.local"
                  class="badge text-bg-info ms-1"
                  :title="t('users.server_machine_tip')"
                  >{{ t('users.server_machine') }}</span
                >
              </td>
              <td>
                <span class="badge text-bg-light border" :title="u.perms.join(', ')">{{
                  u.role
                }}</span>
              </td>
              <td class="d-none d-md-table-cell small">
                <TimeText :at="u.last_login" :none="t('users.never')" />
              </td>
              <td class="text-end text-nowrap">
                <button
                  class="opens btn btn-sm btn-outline-secondary py-0"
                  :disabled="busy"
                  @click="open('perms', u)"
                >
                  {{ t('users.permissions') }}
                </button>
                <button
                  class="opens btn btn-sm btn-outline-secondary py-0 ms-1"
                  :disabled="busy"
                  @click="open('password', u)"
                >
                  {{ t('users.password') }}
                </button>
                <button
                  class="opens btn btn-sm btn-outline-secondary py-0 ms-1"
                  :disabled="busy"
                  :data-test="`user-rename-${u.name}`"
                  @click="open('rename', u)"
                >
                  {{ t('users.rename') }}
                </button>
                <button
                  v-if="!u.local"
                  class="opens btn btn-sm btn-outline-secondary py-0 ms-1"
                  :disabled="busy"
                  :title="t('users.server_user_tip')"
                  @click="beLocal(u)"
                >
                  {{ t('users.server_user') }}
                </button>
                <button
                  class="btn btn-sm btn-outline-secondary py-0 ms-1"
                  :disabled="busy"
                  :title="t('users.log_out_tip')"
                  @click="endLogins(u)"
                >
                  {{ t('plan.verb.log_out') }}
                </button>
                <button
                  class="opens btn btn-sm btn-outline-danger py-0 ms-1"
                  :disabled="busy || (u.admin && admins <= 1)"
                  :title="u.admin && admins <= 1 ? t('users.last_admin') : ''"
                  :data-test="`user-rm-${u.name}`"
                  @click="removeUser(u)"
                >
                  <i class="bi bi-trash" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <template #tokens>
      <p class="small text-secondary">
        <i18n-t keypath="users.tokens.intro" scope="global"
          ><template #header><code>Authorization: Bearer &lt;token&gt;</code></template></i18n-t
        >
        <template v-if="!isAdmin">{{ ' ' + t('users.tokens.intro_own') }}</template>
      </p>
      <div class="mb-2">
        <button
          class="opens btn btn-sm btn-outline-primary"
          data-test="token-add"
          @click="open('token')"
        >
          {{ t('users.tokens.add') }}
        </button>
      </div>
      <LoadState
        :loading="tokens.loading.value && !tokens.data.value"
        :error="tokens.error.value"
        :empty="tokens.data.value && !tokens.data.value.length"
        :empty-text="t('users.tokens.none')"
      />
      <table v-if="tokens.data.value?.length" class="table table-sm" data-test="tokens-table">
        <thead>
          <tr>
            <SortTh :t="tokenTable" col="name">{{ t('users.column.name') }}</SortTh
            ><SortTh :t="tokenTable" col="role">{{ t('users.column.role') }}</SortTh
            ><SortTh :t="tokenTable" col="made" class="d-none d-md-table-cell">{{
              t('users.column.made')
            }}</SortTh
            ><SortTh :t="tokenTable" col="used" class="d-none d-md-table-cell">{{
              t('users.column.last_used')
            }}</SortTh>
            <th />
          </tr>
        </thead>
        <tbody>
          <tr v-for="k in tokenTable.rows.value" :key="k.name">
            <td>{{ k.name }}</td>
            <td>
              <span class="badge text-bg-light border" :title="k.scopes.join(', ')">{{
                k.role
              }}</span>
            </td>
            <td class="d-none d-md-table-cell small">
              <TimeText :at="k.created" mode="date" /><template v-if="k.owner">
                · {{ t('users.tokens.owner', { owner: k.owner }) }}</template
              >
            </td>
            <td class="d-none d-md-table-cell small">
              <template v-if="k.last_used"
                ><TimeText :at="k.last_used" /> · {{ k.last_address }}</template
              ><template v-else>{{ t('users.never') }}</template>
            </td>
            <td class="text-end">
              <button
                class="btn btn-sm btn-link text-danger py-0"
                :disabled="busy"
                :title="t('plan.verb.remove')"
                @click="removeToken(k)"
              >
                <i class="bi bi-trash" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </template>
  </SidePanes>

  <FormModal
    :title="form ? titles[form] + (target ? `: ${target.name}` : '') : ''"
    :open="!!form"
    :disabled="!valid"
    :busy="busy"
    :submit-text="t('plan.verb.save')"
    @close="close"
    @submit="submit"
  >
    <div v-if="form === 'add' || form === 'token' || form === 'rename'" class="mb-3">
      <label class="form-label" for="u-name">{{ t('users.name') }}</label>
      <input
        id="u-name"
        v-model="name"
        class="form-control"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        :placeholder="form === 'token' ? t('users.tokens.name_placeholder') : ''"
        data-test="u-name"
      />
    </div>
    <div v-if="form === 'add' || form === 'password'" class="mb-3">
      <label class="form-label" for="u-password">{{ t('users.password') }}</label>
      <input
        id="u-password"
        v-model="password"
        type="password"
        class="form-control"
        autocomplete="new-password"
        data-test="u-password"
      />
      <div class="form-text">{{ t('users.password_hint') }}</div>
    </div>
    <div v-if="form === 'rename'" class="form-text mb-2">{{ t('users.rename_hint') }}</div>
    <div v-if="form !== 'password' && form !== 'rename'">
      <div class="form-label">{{ t('users.role') }}</div>
      <div v-for="r in roles" :key="r.name" class="form-check">
        <input
          :id="`role-${r.name}`"
          class="form-check-input"
          type="radio"
          name="role"
          :checked="role === r.name"
          :data-test="`role-${r.name}`"
          @change="pickRole(r.name)"
        />
        <label class="form-check-label" :for="`role-${r.name}`"
          ><span class="text-capitalize fw-semibold">{{ r.name }}</span>
          <span class="small text-secondary">· {{ r.line }}</span></label
        >
      </div>
      <div v-if="role === 'custom'" class="form-text">
        {{ t('users.custom', { perms: perms.join(', ') || t('users.nothing') }) }}
      </div>
      <div v-if="role === 'admin'" class="alert alert-warning py-1 px-2 small mt-2 mb-0">
        {{ t('users.admin_warning') }}
      </div>
      <div v-if="role !== 'admin'" class="form-check mt-2">
        <input
          id="perm-tokens"
          v-model="canTokens"
          class="form-check-input"
          type="checkbox"
          data-test="perm-tokens"
        />
        <label class="form-check-label" for="perm-tokens"
          >{{ t('users.can_tokens') }}
          <span class="small text-secondary">{{ t('users.can_tokens_note') }}</span></label
        >
      </div>
      <button
        type="button"
        class="btn btn-link btn-sm px-0 mt-1"
        data-test="show-all"
        @click="showAll = !showAll"
      >
        {{ showAll ? t('users.hide_permissions') : t('users.show_permissions') }}
      </button>
      <div v-if="showAll">
        <div
          v-for="p in permissions.data.value?.permissions ?? []"
          :key="p.name"
          class="form-check"
        >
          <input
            :id="`perm-${p.name}`"
            class="form-check-input"
            type="checkbox"
            :checked="perms.includes(p.name)"
            :disabled="always.includes(p.name)"
            @change="togglePerm(p.name, ($event.target as HTMLInputElement).checked)"
          />
          <label class="form-check-label" :for="`perm-${p.name}`"
            >{{ p.name }} <span class="small text-secondary">· {{ p.line }}</span></label
          >
        </div>
      </div>
    </div>
  </FormModal>

  <FormModal
    :title="t('users.tokens.made')"
    :open="!!secret"
    :submit-text="t('users.tokens.done')"
    @close="secret = undefined"
    @submit="secret = undefined"
  >
    <i18n-t keypath="users.tokens.shown_once" tag="p" scope="global"
      ><template #name
        ><b>{{ secret?.name }}</b></template
      ></i18n-t
    >
    <div class="input-group">
      <input
        class="form-control font-monospace"
        readonly
        :value="secret?.secret"
        data-test="token-secret"
        @focus="($event.target as HTMLInputElement).select()"
      />
      <button
        class="btn btn-outline-secondary"
        type="button"
        :title="t('users.tokens.copy')"
        @click="copySecret"
      >
        <i class="bi bi-clipboard" />
      </button>
    </div>
  </FormModal>
</template>

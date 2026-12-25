<script setup lang="ts">
import SettingLink from '@/components/SettingLink.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { ReaderConn, ReaderSync } from '@/api/schemas'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import NoteBox from '@/components/NoteBox.vue'
import TimeText from '@/components/TimeText.vue'
import { numberRanges } from '@/composables/leftOut'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useConfirm } from '@/stores/confirm'
import { useStatus } from '@/stores/status'

const { t, te } = useI18n()

// your readers (Komga, Kavita): connected with an address and an API key, then what was read
// there is marked read here, shown before it is
const st = useStatus()
const action = useAction()
const list = useLoad(() => ok(client.GET('/v1/me/readers')))
const canConnect = computed(() => st.allows('PUT /v1/me/readers/{reader}'))
const path = (r: ReaderConn) => ({ params: { path: { reader: r.reader } } })

const editing = ref<ReaderConn>()
const url = ref('')
const key = ref('')
const trackers = ref(true)
function edit(r: ReaderConn) {
  editing.value = r
  url.value = r.url ?? ''
  key.value = ''
  trackers.value = !r.no_trackers
}
async function connect() {
  const r = editing.value!
  const conn = await action.run(
    () =>
      ok(
        client.PUT('/v1/me/readers/{reader}', {
          ...path(r),
          body: { url: url.value.trim(), key: key.value.trim(), no_trackers: !trackers.value }
        })
      ),
    (c) => t('readers.connected', { name: c.name, account: c.account ?? '' })
  )
  key.value = ''
  if (!conn) return
  editing.value = undefined
  list.load()
  if (!r.url) openSync(conn)
}
async function disconnect(r: ReaderConn) {
  if (
    !(await useConfirm().ask({
      title: t('readers.disconnect_title', { name: r.name }),
      body: t('readers.disconnect_body'),
      verb: t('readers.disconnect'),
      danger: true
    }))
  )
    return
  await action.run(
    () => ok(client.DELETE('/v1/me/readers/{reader}', path(r))),
    t('readers.disconnected', { name: r.name })
  )
  list.load()
}

const syncing = ref<ReaderConn>()
const how = ref('new')
const plan = ref<ReaderSync>()
const error = ref('')
const choices = computed(() => [
  { value: 'new', label: t('readers.scope.new') },
  { value: 'all', label: t('readers.scope.all'), help: t('readers.scope.all_help') }
])
function openSync(r: ReaderConn) {
  how.value = 'new'
  syncing.value = r
}
const sync = (r: ReaderConn, planOnly: boolean) =>
  ok(
    client.POST('/v1/me/readers/{reader}/sync', {
      ...path(r),
      body: { all: how.value === 'all', plan: planOnly }
    })
  )
let round = 0
watch([syncing, how], async () => {
  const mine = ++round
  plan.value = undefined
  error.value = ''
  if (!syncing.value) return
  try {
    const p = await sync(syncing.value, true)
    if (mine === round) plan.value = p
  } catch (e) {
    if (mine === round) error.value = errorMessage(e)
  }
})
async function mark() {
  const done = await action.run(
    () => sync(syncing.value!, false),
    (r) => t('readers.marked', { n: r.marked }, r.marked)
  )
  if (!done) return
  syncing.value = undefined
  list.load()
}
</script>

<template>
  <section class="card mb-4" data-test="section-readers">
    <p class="small text-secondary px-3 pt-2 mb-2">{{ t('readers.intro') }}</p>
    <LoadState
      class="mx-3"
      :loading="list.loading.value && !list.data.value"
      :error="list.error.value"
    />
    <ul class="list-group list-group-flush">
      <li
        v-for="r in list.data.value"
        :key="r.reader"
        class="list-group-item d-flex flex-wrap align-items-center gap-2"
        :data-test="`reader-${r.reader}`"
      >
        <span class="fw-semibold">{{ r.name }}</span>
        <template v-if="r.url">
          <span>{{ r.account }}</span>
          <span class="small text-secondary text-break">{{ r.url }}</span>
          <span v-if="r.names_only" class="small text-warning-emphasis" data-test="names-only"
            ><i class="bi bi-exclamation-triangle me-1" />{{ t('readers.names_only') }}</span
          >
          <span v-if="r.last?.error" class="small text-danger text-break">{{ r.last.error }}</span>
          <span v-else class="small text-secondary">
            <template v-if="r.last"
              >{{ t('readers.last') }}&#32;<TimeText :at="r.last.at" /> ·
              {{ t('readers.last_result', { marked: r.last.marked })
              }}<template v-if="r.last.unmatched">
                ·
                {{ t('readers.unmatched_n', { n: r.last.unmatched }, r.last.unmatched) }}</template
              ></template
            >
            <template v-else>{{ t('readers.never') }}</template>
          </span>
        </template>
        <span v-else class="small text-secondary">{{ t('readers.not_connected') }}</span>
        <span class="ms-auto d-flex gap-2">
          <template v-if="r.url">
            <button
              class="opens btn btn-sm btn-outline-primary"
              :data-test="`sync-${r.reader}`"
              @click="openSync(r)"
            >
              <i class="bi bi-arrow-repeat me-1" />{{ t('readers.sync') }}
            </button>
            <button
              v-if="canConnect"
              class="opens btn btn-sm btn-outline-secondary"
              @click="edit(r)"
            >
              {{ t('readers.edit') }}
            </button>
            <button class="opens btn btn-sm btn-outline-danger" @click="disconnect(r)">
              {{ t('readers.disconnect') }}
            </button>
          </template>
          <button
            v-else-if="canConnect"
            class="opens btn btn-sm btn-outline-primary"
            :data-test="`connect-${r.reader}`"
            @click="edit(r)"
          >
            {{ t('readers.connect') }}
          </button>
        </span>
      </li>
    </ul>
    <div class="small text-secondary px-3 py-2 border-top">
      <div class="fw-semibold">{{ t('readers.caveats.title') }}</div>
      <ul class="mb-1 ps-3">
        <li>{{ t('readers.caveats.item_admin') }}</li>
        <li>{{ t('readers.caveats.item_volume') }}</li>
        <li>{{ t('readers.caveats.item_moved') }}</li>
        <li>{{ t('readers.caveats.item_kinds') }}</li>
      </ul>
      {{ t('readers.job') }}
      <SettingLink setting="jobs.readers.interval">{{ t('readers.interval') }}</SettingLink>
    </div>
  </section>

  <FormModal
    :title="t('readers.connect_title', { name: editing?.name ?? '' })"
    :open="!!editing"
    :submit-text="t('readers.connect')"
    :disabled="!url.trim() || (!key.trim() && url.trim() !== editing?.url)"
    :busy="action.busy.value"
    data-test="reader-form"
    @close="editing = undefined"
    @submit="connect"
  >
    <label class="form-label" for="reader-url">{{ t('readers.address') }}</label>
    <input
      id="reader-url"
      v-model="url"
      type="url"
      class="form-control"
      placeholder="http://"
      data-test="reader-url"
    />
    <div class="form-text mb-3">{{ t('readers.address_help') }}</div>
    <label class="form-label" for="reader-key">{{ t('readers.key') }}</label>
    <input
      id="reader-key"
      v-model="key"
      type="password"
      autocomplete="off"
      class="form-control"
      :placeholder="editing?.url ? t('readers.key_kept') : ''"
      data-test="reader-key"
    />
    <div v-if="te(`readers.key_help.${editing?.reader}`)" class="form-text mb-3">
      {{ t(`readers.key_help.${editing?.reader}`) }}
    </div>
    <NoteBox v-if="editing?.reader === 'komga'" class="mb-3" data-test="komga-admin">{{
      t('readers.komga_admin')
    }}</NoteBox>
    <div class="form-check form-switch">
      <input id="reader-trackers" v-model="trackers" type="checkbox" class="form-check-input" />
      <label class="form-check-label" for="reader-trackers">{{ t('readers.trackers') }}</label>
    </div>
  </FormModal>

  <FormModal
    :title="t('readers.sync_title', { name: syncing?.name ?? '' })"
    :open="!!syncing"
    :submit-text="t('readers.mark')"
    :disabled="!plan?.marked"
    :busy="action.busy.value"
    size="medium"
    data-test="reader-sync"
    @close="syncing = undefined"
    @submit="mark"
  >
    <ChoiceBoxes v-model="how" :choices="choices" test="reader-scope" />
    <LoadState class="mt-3" :loading="!plan && !error" :error="error" />
    <div v-if="plan" class="mt-3">
      <div class="fw-semibold mb-1" data-test="reader-plan">
        {{
          plan.marked
            ? t('readers.would', { n: plan.marked }, plan.marked)
            : t('readers.nothing', { n: plan.books }, plan.books)
        }}
      </div>
      <ul v-if="plan.mangas.length" class="list-group small mb-3 plan-list">
        <li
          v-for="m in plan.mangas"
          :key="m.manga"
          class="list-group-item px-2 py-1 d-flex flex-wrap gap-2"
        >
          <span class="fw-semibold">{{ m.title }}</span>
          <span class="text-secondary">{{
            t('volumes.chapters', { chapters: numberRanges(m.chapters) })
          }}</span>
        </li>
      </ul>
      <details v-if="plan.unmatched_count" class="small" data-test="reader-unmatched">
        <summary>
          {{ t('readers.unmatched_n', { n: plan.unmatched_count }, plan.unmatched_count) }}
        </summary>
        <p class="text-secondary mb-1">{{ t('readers.unmatched_help') }}</p>
        <ul class="font-monospace mb-0 ps-3 plan-list">
          <li v-for="p in plan.unmatched" :key="p" class="text-break">{{ p }}</li>
          <li v-if="plan.unmatched_count > plan.unmatched.length">
            +{{ plan.unmatched_count - plan.unmatched.length }}
          </li>
        </ul>
      </details>
    </div>
  </FormModal>
</template>

<style scoped>
.plan-list {
  max-height: 40vh;
  overflow: auto;
}
</style>

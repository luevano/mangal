<script setup lang="ts">
import FilterBox from '@/components/FilterBox.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import ProviderMangaField from '@/components/ProviderMangaField.vue'
import TimeText from '@/components/TimeText.vue'
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import GoToRow from '@/components/GoToRow.vue'
import client, { ok } from '@/api/client'
import type { CheckResponse, Watch } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import LiveLog from '@/components/LiveLog.vue'
import LoadState from '@/components/LoadState.vue'
import SectionHead from '@/components/SectionHead.vue'
import PagerNav from '@/components/PagerNav.vue'
import SortTh from '@/components/SortTh.vue'
import { usePager } from '@/composables/usePager'
import { useTable } from '@/composables/useTable'
import { useAction } from '@/composables/useAction'
import { num } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useWatches } from '@/stores/watches'
import { useProviders } from '@/stores/providers'
import ProviderName from '@/components/ProviderName.vue'
import PauseButton from '@/components/PauseButton.vue'
import WatchStates from '@/components/WatchStates.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
crumbs(() => [{ title: t('watches.title') }])
const router = useRouter()
const watches = useWatches()
const action = useAction()
const st = useStatus()
// the text filter, in the query (the funnel's are the table's)
const filter = useQueryRef('q')

onMounted(() => watches.load())

const shown = computed(() => {
  const q = filter.value.toLowerCase()
  return watches.list.filter((w) => {
    return !q || w.title.toLowerCase().includes(q) || w.provider.includes(q)
  })
})

const providers = useProviders()
const providerName = providers.name
const table = useTable(
  shown,
  {
    title: { sort: (w) => w.title },
    provider: {
      sort: (w) => providerName(w.provider),
      filter: (w) => w.provider,
      label: providerName,
      provider: true
    },
    // a watch's states (one of watching/paused, and the problems it has)
    state: {
      filter: (w) => [
        w.enabled ? 'watching' : 'paused',
        ...(w.needs_relink || w.provider_missing ? ['needs_relink'] : []),
        ...(w.last_error ? ['error'] : [])
      ],
      all: () => ['watching', 'paused', 'needs_relink', 'error'],
      label: (v) => t(`watches.filter_state.${v}`)
    },
    last: { sort: (w) => w.last_downloaded },
    checked: { sort: (w) => w.last_checked },
    next: { sort: (w) => w.next_check }
  },
  '',
  false,
  'title'
)
const pager = usePager(table.rows, 100)

function setEnabled(w: Watch, enabled: boolean) {
  action
    .run(
      () =>
        ok(client.PATCH('/v1/watches/{id}', { params: { path: { id: w.id } }, body: { enabled } })),
      t(enabled ? 'watches.toast.resumed' : 'watches.toast.paused', { title: w.title })
    )
    .then(() => watches.load())
}

function check(ids: number[]) {
  action.run(
    () => ok(client.POST('/v1/check', { body: { ids } })),
    (res) => {
      const r = res as CheckResponse
      return r.busy?.length
        ? t('watches.toast.check_started_busy', { run: r.run, busy: r.busy.join(', ') })
        : t('watches.toast.check_started', { run: r.run })
    }
  )
}

const removing = ref<Watch>()
function remove() {
  const w = removing.value
  removing.value = undefined
  if (!w) return
  action
    .run(
      () => ok(client.DELETE('/v1/watches/{id}', { params: { path: { id: w.id } } })),
      t('watches.toast.unwatched', { title: w.title })
    )
    .then(() => watches.load())
}

const addOpen = ref(false)
const add = ref({ provider: '', query: '', manga_id: '', from: '' })
function submitAdd() {
  addOpen.value = false
  const body: { provider: string; query?: string; manga_id?: string; from?: number } = {
    provider: add.value.provider
  }
  if (add.value.manga_id) body.manga_id = add.value.manga_id
  else body.query = add.value.query
  if (add.value.from !== '') body.from = Number(add.value.from)
  action
    .run(
      () => ok(client.POST('/v1/watches', { body })),
      (w) => t('watches.toast.watching', { title: w.title })
    )
    .then(() => watches.load())
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center mb-3">
    <FilterBox
      v-model="filter"
      fields="title, provider"
      :table="table"
      :cols="[
        { col: 'state', title: t('watches.col.state') },
        { col: 'provider', title: t('common.provider') }
      ]"
    />
    <span class="me-auto small text-secondary text-nowrap">{{
      t('watches.count', { n: table.rows.value.length })
    }}</span>
    <RouterLink class="btn btn-sm btn-outline-secondary" :to="{ name: 'runs' }">{{
      t('watches.check_runs')
    }}</RouterLink>
    <button
      v-if="st.allows('POST /v1/watches')"
      class="opens btn btn-sm btn-outline-primary"
      @click="addOpen = true"
    >
      {{ t('plan.verb.add') }}
    </button>
    <button
      v-if="st.allows('POST /v1/check')"
      class="btn btn-sm btn-primary"
      :disabled="action.busy.value"
      @click="check([])"
    >
      {{ t('watches.check_all') }}
    </button>
  </div>
  <LoadState
    :loading="!watches.loaded"
    :error="watches.error"
    :empty="watches.loaded && !shown.length"
    :empty-text="t('watches.none')"
  />
  <table v-if="shown.length" class="table table-sm table-hover" data-test="watches-table">
    <thead>
      <tr>
        <SortTh :t="table" col="title">{{ t('watches.col.title') }}</SortTh>
        <SortTh :t="table" col="provider" class="d-none d-md-table-cell">{{
          t('common.provider')
        }}</SortTh>
        <SortTh :t="table" col="last">{{ t('watches.col.last') }}</SortTh>
        <SortTh :t="table" col="checked" class="d-none d-lg-table-cell">{{
          t('watches.col.checked')
        }}</SortTh>
        <SortTh :t="table" col="next" class="d-none d-lg-table-cell">{{
          t('watches.col.next')
        }}</SortTh>
        <th></th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow
        v-for="w in pager.items.value"
        :key="w.id"
        :to="{ name: 'watch', params: { id: w.id } }"
        :label="t('watches.go_to', { title: w.title })"
        :class="{ 'text-secondary': !w.enabled }"
        data-test="watch-row"
      >
        <td>
          {{ w.title }}
          <WatchStates :watch="w" />
        </td>
        <td class="d-none d-md-table-cell small"><ProviderName :id="w.provider" /></td>
        <td>{{ num(w.last_downloaded) }}</td>
        <td class="d-none d-lg-table-cell small"><TimeText :at="w.last_checked" /></td>
        <td class="d-none d-lg-table-cell small"><TimeText :at="w.next_check" /></td>
        <td class="text-end text-nowrap">
          <button
            v-if="st.allows('POST /v1/check')"
            class="btn btn-sm btn-link py-0"
            :title="t('watches.check_now')"
            @click="check([w.id])"
          >
            <i class="bi bi-arrow-repeat" />
          </button>
          <PauseButton
            v-if="!w.hold && st.allows('PATCH /v1/watches/{id}')"
            compact
            :paused="!w.enabled"
            @toggle="setEnabled(w, !w.enabled)"
          />
          <button
            v-if="w.library_manga"
            class="btn btn-sm btn-link py-0"
            :title="t('watches.library_manga')"
            @click="router.push({ name: 'library-manga', params: { id: w.library_manga } })"
          >
            <i class="bi bi-collection" />
          </button>
          <button
            v-if="st.allows('DELETE /v1/watches/{id}')"
            class="btn btn-sm btn-link text-danger py-0"
            :title="t('watches.remove.tip')"
            @click="removing = w"
          >
            <i class="bi bi-trash" />
          </button>
        </td>
      </GoToRow>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />

  <SectionHead icon="bi-broadcast" :title="t('watches.live')" />
  <LiveLog :events="watches.live" />

  <FormModal
    :title="t('watches.remove.title', { title: removing?.title ?? '' })"
    :open="!!removing"
    :submit-text="t('plan.verb.remove')"
    @close="removing = undefined"
    @submit="remove"
  >
    <p class="small mb-0">{{ t('watches.remove.body') }}</p>
  </FormModal>

  <FormModal
    size="lg"
    :title="t('watches.add.title')"
    :open="addOpen"
    :submit-text="t('plan.verb.add')"
    :disabled="!add.provider || (!add.query && !add.manga_id)"
    @close="addOpen = false"
    @submit="submitAdd"
  >
    <ProviderMangaField v-model="add" :query-placeholder="t('watches.add.query_placeholder')" />
    <label class="form-label small mb-0">{{ t('watches.add.from') }}</label>
    <input v-model="add.from" type="number" step="any" class="form-control form-control-sm" />
  </FormModal>
</template>

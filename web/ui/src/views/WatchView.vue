<script setup lang="ts">
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import GoToCard from '@/components/GoToCard.vue'
import ProviderMangaField from '@/components/ProviderMangaField.vue'
import TimeText from '@/components/TimeText.vue'
import PauseButton from '@/components/PauseButton.vue'
import WatchStates from '@/components/WatchStates.vue'
import { watchStates } from '@/composables/watchState'
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import GoToRow from '@/components/GoToRow.vue'
import client, { ok } from '@/api/client'
import type { CheckResponse } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import HoldDialog from '@/components/HoldDialog.vue'
import LiveLog from '@/components/LiveLog.vue'
import LoadState from '@/components/LoadState.vue'
import SectionHead from '@/components/SectionHead.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { num } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useWatches } from '@/stores/watches'
import ProviderName from '@/components/ProviderName.vue'
import { useI18n } from 'vue-i18n'
import { tCode } from '@/i18n'

const { t } = useI18n()
// a cron schedule, not words
const cronExample = '0 */6 * * *'
const route = useRoute()
const router = useRouter()
const id = computed(() => Number(route.params.id))
const watches = useWatches()
const action = useAction()
const st = useStatus()

const w = useLoad(
  () => ok(client.GET('/v1/watches/{id}', { params: { path: { id: id.value } } })),
  [id, () => watches.runsVersion]
)
const runs = useLoad(
  () => ok(client.GET('/v1/runs', { params: { query: { watch: id.value, limit: 30 } } })),
  [id, () => watches.runsVersion]
)
crumbs(() => [
  { title: t('watches.title'), to: { name: 'watches' } },
  { title: w.data.value?.title ?? `#${id.value}` }
])

const live = computed(() => watches.live.filter((e) => e.watch === id.value))

function check(gaps = false) {
  action.run(
    () => ok(client.POST('/v1/check', { body: { ids: [id.value], gaps } })),
    (r) => t('watches.toast.check_started', { run: (r as CheckResponse).run })
  )
}
const holdOpen = ref(false)
function setEnabled(enabled: boolean) {
  action
    .run(
      () =>
        ok(
          client.PATCH('/v1/watches/{id}', {
            params: { path: { id: id.value } },
            body: { enabled }
          })
        ),
      t(enabled ? 'watches.toast.resumed' : 'watches.toast.paused', {
        title: w.data.value?.title ?? ''
      })
    )
    .then(() => w.load())
}

const editOpen = ref(false)
const edit = reactive({ schedule: '', gaps: false, anilist_id: '', from: '', skip: '' })
function openEdit() {
  const d = w.data.value
  if (!d) return
  edit.schedule = d.schedule ?? ''
  edit.gaps = !!d.gaps
  edit.anilist_id = String(d.bindings?.find((b) => b.source === 'al')?.id ?? '')
  edit.from = d.last_downloaded !== undefined ? String(d.last_downloaded) : ''
  edit.skip = ''
  editOpen.value = true
}
function submitEdit() {
  editOpen.value = false
  const body: {
    schedule?: string
    gaps?: boolean
    anilist_id?: number
    from?: number
    skip?: number[]
  } = { schedule: edit.schedule, gaps: edit.gaps }
  if (edit.anilist_id !== '') body.anilist_id = Number(edit.anilist_id)
  if (edit.from !== '') body.from = Number(edit.from)
  if (edit.skip.trim()) body.skip = edit.skip.split(/[ ,]+/).filter(Boolean).map(Number)
  action
    .run(
      () => ok(client.PATCH('/v1/watches/{id}', { params: { path: { id: id.value } }, body })),
      t('watches.toast.saved')
    )
    .then(() => w.load())
}

const relinkOpen = ref(false)
const relink = ref({ provider: '', manga_id: '', query: '' })
function openRelink() {
  relink.value.provider = w.data.value?.provider ?? ''
  relink.value.manga_id = ''
  relink.value.query = w.data.value?.title ?? ''
  relinkOpen.value = true
}
function submitRelink() {
  relinkOpen.value = false
  const body: { provider?: string; manga_id?: string; query?: string } = {
    provider: relink.value.provider
  }
  if (relink.value.manga_id) body.manga_id = relink.value.manga_id
  else body.query = relink.value.query
  action
    .run(
      () =>
        ok(client.POST('/v1/watches/{id}/relink', { params: { path: { id: id.value } }, body })),
      (x) => t('watches.toast.relinked', { title: x.title, provider: x.provider })
    )
    .then(() => w.load())
}

const removeOpen = ref(false)
function remove() {
  removeOpen.value = false
  let removed = false
  action
    .run(async () => {
      await ok(client.DELETE('/v1/watches/{id}', { params: { path: { id: id.value } } }))
      removed = true
    }, t('watches.toast.removed'))
    .then(() => {
      if (removed) router.push({ name: 'watches' })
    })
}
</script>

<template>
  <LoadState :loading="w.loading.value && !w.data.value" :error="w.error.value" />
  <template v-if="w.data.value">
    <div class="d-flex flex-wrap gap-2 align-items-center mb-3">
      <h4 class="me-auto mb-0">{{ w.data.value.title }}</h4>
      <template v-if="st.allows('POST /v1/check')">
        <button class="btn btn-sm btn-primary" @click="check()">
          {{ t('watches.check_now') }}
        </button>
        <DownloadProcessingBadge
          :provider="w.data.value.provider"
          :manga-id="w.data.value.manga_id"
          :title="w.data.value.title"
        />
        <button
          class="btn btn-sm btn-outline-primary"
          :title="t('watches.page.fill_gaps_tip')"
          @click="check(true)"
        >
          {{ t('watches.page.fill_gaps') }}
        </button>
      </template>
      <template v-if="!w.data.value.hold && st.allows('PATCH /v1/watches/{id}')">
        <PauseButton :paused="!w.data.value.enabled" @toggle="setEnabled(!w.data.value.enabled)" />
      </template>
      <button
        v-if="st.allows('POST /v1/watches/{id}/hold')"
        class="opens btn btn-sm btn-outline-secondary"
        data-test="hold"
        @click="holdOpen = true"
      >
        {{ t('watches.page.hold') }}
      </button>
      <button
        v-if="st.allows('PATCH /v1/watches/{id}')"
        class="opens btn btn-sm btn-outline-primary"
        @click="openEdit"
      >
        {{ t('watches.page.edit') }}
      </button>
      <button
        v-if="st.allows('POST /v1/watches/{id}/relink')"
        class="opens btn btn-sm btn-outline-primary"
        @click="openRelink"
      >
        {{ t('watches.page.relink') }}
      </button>
      <button
        v-if="st.allows('DELETE /v1/watches/{id}')"
        class="opens btn btn-sm btn-outline-danger"
        @click="removeOpen = true"
      >
        {{ t('plan.verb.remove') }}
      </button>
    </div>
    <!-- where it is: the provider's manga, the library's, as go-to cards (no bare links) -->
    <div class="row row-cols-1 row-cols-md-2 g-2 mb-3" data-test="watch-places">
      <div class="col">
        <GoToCard
          class="h-100"
          icon="bi-plug"
          :title="t('watches.page.provider')"
          :to="{
            name: 'provider-manga',
            params: { provider: w.data.value.provider, manga: w.data.value.manga_id }
          }"
        >
          <template #side
            ><span class="small"
              ><ProviderName :id="w.data.value.provider" icon /> · {{ w.data.value.manga_id }}</span
            ></template
          >
        </GoToCard>
      </div>
      <div v-if="w.data.value.library_manga" class="col">
        <GoToCard
          class="h-100"
          icon="bi-collection"
          :title="t('watches.page.library')"
          :to="{ name: 'library-manga', params: { id: w.data.value.library_manga } }"
        >
          <template #side
            ><span class="small text-truncate">{{ w.data.value.title }}</span></template
          >
          <div
            v-if="w.data.value.library_issue || w.data.value.library_note"
            class="small"
            data-test="library-issue"
          >
            <span v-if="w.data.value.library_issue" class="text-warning-emphasis">{{
              tCode(
                w.data.value.library_issue_code,
                w.data.value.library_issue_args,
                w.data.value.library_issue
              )
            }}</span>
            <span v-if="w.data.value.library_note" class="text-secondary">
              {{ w.data.value.library_issue ? '· ' : ''
              }}{{
                tCode(
                  w.data.value.library_note_code,
                  w.data.value.library_note_args,
                  w.data.value.library_note
                )
              }}</span
            >
          </div>
        </GoToCard>
      </div>
    </div>
    <dl class="row small">
      <dt class="col-sm-3">{{ t('watches.page.state') }}</dt>
      <dd class="col-sm-9">
        <span v-if="!watchStates(w.data.value).length">{{ t('watches.page.watched') }}</span
        ><WatchStates :watch="w.data.value" /><PublicationBadge
          v-if="w.data.value.status"
          :status="w.data.value.status"
          class="ms-1"
        />
        <div v-if="w.data.value.needs_relink && w.data.value.relink_reason" class="text-warning">
          {{
            tCode(
              w.data.value.relink_reason_code,
              w.data.value.relink_reason_args,
              w.data.value.relink_reason
            )
          }}
        </div>
        <div
          v-if="w.data.value.coverage && !w.data.value.needs_relink"
          class="text-warning"
          data-test="coverage"
        >
          {{ t('watches.page.coverage', { coverage: w.data.value.coverage }) }}
        </div>
      </dd>
      <dt class="col-sm-3">{{ t('watches.page.last_downloaded') }}</dt>
      <dd class="col-sm-9">{{ num(w.data.value.last_downloaded) || '—' }}</dd>
      <dt class="col-sm-3">{{ t('watches.page.schedule') }}</dt>
      <dd class="col-sm-9">
        {{
          w.data.value.gaps
            ? t('watches.page.gaps', {
                schedule: w.data.value.schedule || t('watches.page.default')
              })
            : w.data.value.schedule || t('watches.page.default')
        }}
      </dd>
      <dt class="col-sm-3">{{ t('watches.page.checked') }}</dt>
      <dd class="col-sm-9">
        <TimeText :at="w.data.value.last_checked" :none="t('watches.page.never')" />
      </dd>
      <dt class="col-sm-3">{{ t('watches.page.next_check') }}</dt>
      <dd class="col-sm-9"><TimeText :at="w.data.value.next_check" /></dd>
      <template v-if="w.data.value.last_error">
        <dt class="col-sm-3">{{ t('watches.page.last_error') }}</dt>
        <dd class="col-sm-9 text-danger">
          {{
            t('watches.page.error_count', {
              error: w.data.value.last_error,
              n: w.data.value.failures ?? 0
            })
          }}
        </dd>
      </template>
    </dl>

    <div class="row g-3">
      <div class="col-12 col-xl-6">
        <SectionHead icon="bi-list-check" :title="t('watches.page.checks')" />
        <LoadState
          :loading="runs.loading.value && !runs.data.value"
          :error="runs.error.value"
          :empty="runs.data.value && !runs.data.value.length"
          :empty-text="t('watches.page.never_checked')"
        />
        <table v-if="runs.data.value?.length" class="table table-sm">
          <thead>
            <tr>
              <th>{{ t('watches.page.col.run') }}</th>
              <th>{{ t('watches.page.col.kind') }}</th>
              <th>{{ t('watches.page.col.started') }}</th>
              <th class="text-end">{{ t('watches.page.col.new') }}</th>
              <th class="text-end">{{ t('watches.page.col.errors') }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <GoToRow
              v-for="r in runs.data.value"
              :key="r.id"
              :to="{ name: 'run', params: { id: r.id } }"
              :label="t('watches.page.run_row', { id: r.id })"
              data-test="run-row"
            >
              <td>#{{ r.id }}</td>
              <td class="small">{{ r.kind }}</td>
              <td class="small"><TimeText :at="r.started" mode="date" /></td>
              <td class="text-end">{{ r.new_chapters }}</td>
              <td class="text-end">{{ r.errors }}</td>
            </GoToRow>
          </tbody>
        </table>
      </div>
      <div class="col-12 col-xl-6">
        <SectionHead icon="bi-broadcast" :title="t('watches.page.live')" />
        <LiveLog :events="live" />
      </div>
    </div>
  </template>

  <HoldDialog
    :open="holdOpen"
    :title="w.data.value?.title ?? ''"
    :watch="id"
    :hold="w.data.value?.hold"
    :provider="w.data.value?.needs_relink && w.data.value?.relink_kind === 'provider'"
    :status="w.data.value?.status"
    :coverage="w.data.value?.coverage"
    @close="holdOpen = false"
    @done="w.load()"
  />

  <FormModal
    :title="t('watches.edit.title')"
    :open="editOpen"
    :submit-text="t('plan.verb.save')"
    @close="editOpen = false"
    @submit="submitEdit"
  >
    <label class="form-label small mb-0">{{ t('watches.edit.schedule') }}</label>
    <input
      v-model.trim="edit.schedule"
      class="form-control form-control-sm mb-2"
      :placeholder="cronExample"
    />
    <div class="form-check form-switch mb-2">
      <input
        id="eg"
        v-model="edit.gaps"
        class="form-check-input"
        type="checkbox"
        role="switch"
      /><label class="form-check-label" for="eg">{{ t('watches.edit.gaps') }}</label>
    </div>
    <label class="form-label small mb-0">{{ t('watches.edit.anilist_id') }}</label>
    <input v-model.trim="edit.anilist_id" type="number" class="form-control form-control-sm mb-2" />
    <label class="form-label small mb-0">{{ t('watches.edit.from') }}</label>
    <input
      v-model.trim="edit.from"
      type="number"
      step="any"
      class="form-control form-control-sm mb-2"
    />
    <label class="form-label small mb-0">{{ t('watches.edit.skip') }}</label>
    <input v-model="edit.skip" class="form-control form-control-sm" placeholder="12, 13.5" />
  </FormModal>

  <FormModal
    size="lg"
    :title="t('watches.relink_form.title')"
    :open="relinkOpen"
    :submit-text="t('watches.relink_form.submit')"
    :disabled="!relink.provider || (!relink.manga_id && !relink.query)"
    @close="relinkOpen = false"
    @submit="submitRelink"
  >
    <ProviderMangaField v-model="relink" />
  </FormModal>

  <FormModal
    :title="t('watches.remove.title', { title: w.data.value?.title ?? '' })"
    :open="removeOpen"
    :submit-text="t('plan.verb.remove')"
    @close="removeOpen = false"
    @submit="remove"
  >
    <p class="small mb-0">{{ t('watches.remove.body') }}</p>
  </FormModal>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { TrackerReadSync } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import SettingLink from '@/components/SettingLink.vue'
import TimeText from '@/components/TimeText.vue'
import { numberRanges } from '@/composables/leftOut'
import { useTrackerReads } from '@/composables/trackerReads'

// your reads from your trackers: the scheduled sync's switch, its times, and a sync now,
// shown before it marks anything
const { t } = useI18n()
const { state, action, allowed, setAuto } = useTrackerReads()

const open = ref(false)
const plan = ref<TrackerReadSync>()
const error = ref('')
let round = 0
const sync = (planOnly: boolean) =>
  ok(client.POST('/v1/me/tracking/reads', { body: { plan: planOnly } }))
async function preview() {
  const mine = ++round
  open.value = true
  plan.value = undefined
  error.value = ''
  try {
    const p = await sync(true)
    if (mine === round) plan.value = p
  } catch (e) {
    if (mine === round) error.value = errorMessage(e)
  }
}
async function mark() {
  const done = await action.run(
    () => sync(false),
    (r) => t('readers.marked', { n: r.marked }, r.marked)
  )
  if (!done) return
  open.value = false
  state.load()
}
</script>

<template>
  <section v-if="allowed" class="card mb-4" data-test="section-tracker-reads">
    <div class="d-flex flex-wrap align-items-center gap-2 px-3 py-2">
      <span class="fw-semibold">{{ t('accounts.reads.title') }}</span>
      <template v-if="state.data.value">
        <div class="form-check form-switch mb-0">
          <input
            id="reads-auto"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :checked="state.data.value.auto"
            :disabled="action.busy.value"
            data-test="reads-auto"
            @change="setAuto(($event.target as HTMLInputElement).checked)"
          />
          <label class="form-check-label" for="reads-auto">{{ t('accounts.reads.auto') }}</label>
        </div>
        <span class="small text-secondary">
          <template v-if="state.data.value.last"
            >{{ t('accounts.reads.last') }}&#32;<TimeText :at="state.data.value.last.at" /> ·
            {{
              t('accounts.reads.last_result', { marked: state.data.value.last.marked })
            }}</template
          >
          <template v-else>{{ t('accounts.reads.never') }}</template>
          <template v-if="state.data.value.next">
            · {{ t('accounts.reads.next') }}&#32;<TimeText :at="state.data.value.next"
          /></template>
        </span>
        <SettingLink v-if="state.data.value.job_off" setting="jobs.trackers.enabled">{{
          t('tracking.reads.job_off')
        }}</SettingLink>
      </template>
      <button
        class="opens btn btn-sm btn-outline-primary ms-auto"
        data-test="reads-sync"
        @click="preview"
      >
        <i class="bi bi-arrow-repeat me-1" />{{ t('accounts.reads.sync') }}
      </button>
    </div>
    <p class="small text-secondary px-3 mb-2">{{ t('accounts.reads.intro') }}</p>
    <p v-if="state.data.value?.last?.error" class="small text-danger text-break px-3 mb-2">
      {{ state.data.value.last.error }}
    </p>
    <LoadState class="mx-3" :loading="false" :error="state.error.value" />
  </section>

  <FormModal
    :title="t('accounts.reads.preview_title')"
    :open="open"
    :submit-text="t('accounts.reads.mark')"
    :disabled="!plan?.marked"
    :busy="action.busy.value"
    size="medium"
    data-test="reads-preview"
    @close="open = false"
    @submit="mark"
  >
    <LoadState :loading="!plan && !error" :error="error" />
    <div v-if="plan">
      <div class="fw-semibold mb-1" data-test="reads-plan">
        {{
          plan.marked
            ? t('accounts.reads.would', { n: plan.marked }, plan.marked)
            : t('accounts.reads.nothing')
        }}
      </div>
      <p v-if="plan.error" class="small text-danger text-break mb-1">{{ plan.error }}</p>
      <ul v-if="plan.mangas.length" class="list-group small plan-list">
        <li
          v-for="m in plan.mangas"
          :key="m.manga"
          class="list-group-item px-2 py-1 d-flex flex-wrap gap-2"
        >
          <span class="fw-semibold">{{ m.title }}</span>
          <span class="text-secondary">{{
            t('volumes.chapters', { chapters: numberRanges(m.chapters) })
          }}</span>
          <span class="text-secondary ms-auto">{{
            t('accounts.reads.up_to', { n: m.progress, trackers: m.trackers.join(', ') })
          }}</span>
        </li>
      </ul>
    </div>
  </FormModal>
</template>

<style scoped>
.plan-list {
  max-height: 40vh;
  overflow: auto;
}
</style>

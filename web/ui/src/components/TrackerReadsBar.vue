<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import SettingLink from '@/components/SettingLink.vue'
import TimeText from '@/components/TimeText.vue'
import { useTrackerReads } from '@/composables/trackerReads'

// on a library manga's tracking header: when your trackers were last read and when they are
// next, and this manga's switch; a button to opt in before that
const props = defineProps<{ manga: number }>()
const { t } = useI18n()
const { state, action, allowed, setAuto } = useTrackerReads(() => props.manga)

async function setManga(on: boolean) {
  await action.run(() =>
    ok(
      client.PUT('/v1/me/tracking/reads/{id}', {
        params: { path: { id: props.manga } },
        body: { off: !on }
      })
    )
  )
  state.load()
}
</script>

<template>
  <template v-if="allowed && state.data.value">
    <button
      v-if="!state.data.value.auto"
      class="btn btn-sm btn-outline-secondary py-0"
      :title="t('tracking.reads.opt_in_tip')"
      :disabled="action.busy.value"
      data-test="reads-opt-in"
      @click="setAuto(true)"
    >
      {{ t('tracking.reads.opt_in') }}
    </button>
    <template v-else>
      <span class="small text-secondary align-self-center" data-test="reads-times">
        <template v-if="state.data.value.last"
          >{{ t('tracking.reads.synced') }}&#32;<TimeText :at="state.data.value.last.at"
        /></template>
        <template v-else>{{ t('tracking.reads.never') }}</template>
        <template v-if="state.data.value.next">
          · {{ t('tracking.reads.next') }}&#32;<TimeText :at="state.data.value.next"
        /></template>
        <i
          v-if="state.data.value.last?.error"
          class="bi bi-exclamation-triangle text-warning-emphasis ms-1"
          :title="state.data.value.last.error"
        />
      </span>
      <SettingLink v-if="state.data.value.job_off" setting="jobs.trackers.enabled">{{
        t('tracking.reads.job_off')
      }}</SettingLink>
      <div
        class="form-check form-switch small mb-0 align-self-center"
        :title="t('tracking.reads.auto_tip')"
      >
        <input
          id="reads-manga"
          class="form-check-input"
          type="checkbox"
          role="switch"
          :checked="!state.data.value.off"
          :disabled="action.busy.value"
          data-test="reads-manga"
          @change="setManga(($event.target as HTMLInputElement).checked)"
        />
        <label class="form-check-label" for="reads-manga">{{ t('tracking.reads.auto') }}</label>
      </div>
    </template>
  </template>
</template>

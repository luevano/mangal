<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import SettingLink from '@/components/SettingLink.vue'
import { ago } from '@/composables/format'
import { useTrackerReads } from '@/composables/trackerReads'
import { useConfirm } from '@/stores/confirm'

// on a library manga's tracking header: this manga's automatic sync, with when your trackers
// were last read and when they are next. It's your account's setting first: turning it on asks,
// saying so, and from then on the switch is this manga's
const props = defineProps<{ manga: number }>()
const { t } = useI18n()
const { state, action, allowed, setAuto } = useTrackerReads(() => props.manga)

const on = computed(() => !!state.data.value?.auto && !state.data.value.off)
const tip = computed(() => {
  const s = state.data.value
  if (!s?.auto) return t('tracking.reads.auto_tip')
  return [
    t('tracking.reads.auto_tip'),
    s.last ? t('tracking.reads.synced', { at: ago(s.last.at) }) : t('tracking.reads.never'),
    s.next ? t('tracking.reads.next', { at: ago(s.next) }) : ''
  ]
    .filter(Boolean)
    .join('\n')
})
async function toggle(e: Event) {
  const box = e.target as HTMLInputElement
  const want = box.checked
  if (want && !state.data.value!.auto) {
    // not on until it's confirmed
    box.checked = false
    const sure = await useConfirm().ask({
      title: t('tracking.reads.confirm_title'),
      body: t('tracking.reads.confirm'),
      verb: t('tracking.reads.confirm_verb')
    })
    if (!sure) return
    await setAuto(true)
    if (!state.data.value?.off) return
  }
  await setManga(want)
}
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
    <div
      class="form-check form-switch small mb-0 align-self-center"
      :title="tip"
      data-test="reads-times"
    >
      <input
        id="reads-manga"
        class="form-check-input"
        type="checkbox"
        role="switch"
        :checked="on"
        :disabled="action.busy.value"
        data-test="reads-manga"
        @change="toggle"
      />
      <label class="form-check-label" for="reads-manga"
        ><i class="bi bi-arrow-repeat me-1" />{{ t('tracking.reads.auto') }}</label
      >
    </div>
    <i
      v-if="state.data.value.auto && state.data.value.last?.error"
      class="bi bi-exclamation-triangle text-warning-emphasis align-self-center"
      :title="state.data.value.last.error"
      data-test="reads-error"
    />
    <SettingLink
      v-if="state.data.value.auto && state.data.value.job_off"
      setting="jobs.trackers.enabled"
      >{{ t('tracking.reads.job_off') }}</SettingLink
    >
  </template>
</template>

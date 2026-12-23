<script setup lang="ts">
import ProviderName from '@/components/ProviderName.vue'
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import type { JobKind } from '@/api/schemas'
import FormModal from './FormModal.vue'
import { useAction } from '@/composables/useAction'
import { changes, formOf, type SettingsForm } from '@/composables/jobKinds'
import { useI18n } from 'vue-i18n'

// the settings of a job kind (an admin's): on, its schedule, the pause between requests
// and each provider's on, off or own interval; saved in the config file
const props = defineProps<{ open: boolean; kind: JobKind }>()
const emit = defineEmits<{ close: []; done: [k: JobKind] }>()
const action = useAction()
const { t } = useI18n()

const was = ref<SettingsForm>(formOf(props.kind, ''))
const form = ref<SettingsForm>(formOf(props.kind, ''))
watch(
  () => props.open,
  (open) => {
    if (!open) return
    was.value = formOf(props.kind, props.kind.delay ?? '')
    form.value = formOf(props.kind, props.kind.delay ?? '')
  },
  { immediate: true }
)
const intervalHint = computed(() =>
  t(props.kind.kind === 'check' ? 'jobs.settings.interval_cron' : 'jobs.settings.interval_duration')
)

async function save() {
  const body = changes(props.kind, was.value, form.value)
  if (!Object.keys(body).length) {
    emit('close')
    return
  }
  const k = await action.run(
    () =>
      ok(
        client.PUT('/v1/jobs/kinds/{kind}/settings', {
          params: { path: { kind: props.kind.kind } },
          body
        })
      ),
    t('jobs.settings.saved')
  )
  if (k) emit('done', k)
}
</script>

<template>
  <FormModal
    :open="open"
    :title="t('jobs.settings.title', { title: kind.title })"
    :submit-text="t('jobs.settings.save')"
    size="medium"
    :busy="action.busy.value"
    @close="emit('close')"
    @submit="save"
  >
    <div v-if="!kind.manual" class="form-check form-switch mb-3">
      <input
        id="job-enabled"
        v-model="form.enabled"
        class="form-check-input"
        type="checkbox"
        role="switch"
      />
      <label class="form-check-label" for="job-enabled">{{ t('jobs.settings.enabled') }}</label>
    </div>
    <div v-if="kind.schedule_key" class="mb-3">
      <label class="form-label" for="job-schedule"
        >{{ t('jobs.summary_card.schedule') }}
        <span class="small text-secondary">{{ kind.schedule_key }}</span></label
      >
      <input
        id="job-schedule"
        v-model="form.schedule"
        class="form-control"
        data-test="job-schedule"
      />
      <div class="form-text">
        {{
          t(
            kind.kind === 'check'
              ? 'jobs.settings.schedule_cron'
              : 'jobs.settings.schedule_duration'
          )
        }}
      </div>
    </div>
    <div v-if="kind.delay !== undefined" class="mb-3">
      <label class="form-label" for="job-delay">{{ t('jobs.summary_card.delay') }}</label>
      <input
        id="job-delay"
        v-model="form.delay"
        class="form-control"
        :placeholder="t('jobs.settings.delay_example')"
        data-test="job-delay"
      />
      <div class="form-text">{{ t('jobs.settings.delay_help') }}</div>
    </div>
    <template v-if="kind.providers_key">
      <h6>
        {{ t('jobs.settings.providers') }}
        <span class="small text-secondary">{{ kind.providers_key }}</span>
      </h6>
      <p class="form-text mt-0">{{ t('jobs.settings.providers_help', { hint: intervalHint }) }}</p>
      <div v-for="p in kind.providers" :key="p.provider" class="row g-2 align-items-center mb-1">
        <label
          class="col-6 col-form-label col-form-label-sm text-truncate"
          :for="`job-p-${p.provider}`"
          ><ProviderName :id="p.provider"
        /></label>
        <div class="col-6">
          <input
            :id="`job-p-${p.provider}`"
            v-model="form.providers[p.provider]"
            class="form-control form-control-sm"
            :placeholder="p.default ?? t('jobs.settings.on')"
            :data-test="`job-p-${p.provider}`"
          />
        </div>
      </div>
    </template>
  </FormModal>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import client, { ok } from '@/api/client'
import type { JobKind } from '@/api/schemas'
import JobSettingsDialog from '@/components/JobSettingsDialog.vue'
import PauseButton from '@/components/PauseButton.vue'
import { useAction } from '@/composables/useAction'
import { useStatus } from '@/stores/status'

// a job kind's buttons (the Jobs card's and its own page's): run missing, run all, pause,
// settings; `changed` after each
const props = defineProps<{ kind: JobKind }>()
const emit = defineEmits<{ changed: [] }>()
const st = useStatus()
const action = useAction()
const editing = ref(false)

function run(all: boolean) {
  action
    .run(() => ok(client.POST('/v1/jobs/kinds/{kind}/run', { params: { path: { kind: props.kind.kind } }, body: { all } })), (j) => `Started ${j.title}`)
    .then(() => emit('changed'))
}
function pause() {
  const k = props.kind
  const path = k.paused ? '/v1/jobs/kinds/{kind}/resume' : '/v1/jobs/kinds/{kind}/pause'
  action.run(() => ok(client.POST(path, { params: { path: { kind: k.kind } } })), k.paused ? `${k.title} resumed` : `${k.title} paused`).then(() => emit('changed'))
}
</script>

<template>
  <button v-if="kind.missing !== undefined && st.allows('POST /v1/jobs/kinds/{kind}/run')" class="btn btn-sm btn-primary" :disabled="!!kind.running || !kind.missing" data-test="run-missing" @click="run(false)">
    <i class="bi bi-play me-1" />Run missing
  </button>
  <button v-if="st.allows('POST /v1/jobs/kinds/{kind}/run')" class="btn btn-sm btn-outline-primary" :disabled="!!kind.running" data-test="run-all" @click="run(true)"><i class="bi bi-play-fill me-1" />Run all</button>
  <PauseButton v-if="!kind.manual && st.allows('POST /v1/jobs/kinds/{kind}/pause')" :paused="kind.paused" @toggle="pause" />
  <button v-if="st.allows('PUT /v1/jobs/kinds/{kind}/settings')" class="opens btn btn-sm btn-outline-secondary" data-test="settings" @click="editing = true"><i class="bi bi-gear me-1" />Settings</button>
  <JobSettingsDialog v-if="editing" :open="editing" :kind="kind" @close="editing = false" @done="(editing = false), emit('changed')" />
</template>

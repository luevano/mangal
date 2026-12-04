<script setup lang="ts">
import client, { ok } from '@/api/client'
import { useAction } from '@/composables/useAction'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

// a disabled provider's page: why it shows nothing, and Enable for whoever may
const props = defineProps<{ provider: string }>()
const emit = defineEmits<{ enabled: [] }>()
const providers = useProviders()
const st = useStatus()
const action = useAction()

async function enable() {
  const r = await action.run(() => ok(client.PUT('/v1/providers/{provider}/disabled', { params: { path: { provider: props.provider } }, body: { disabled: false } })).then(() => true), `${providers.name(props.provider)} enabled`)
  if (!r) return
  await providers.reload()
  emit('enabled')
}
</script>

<template>
  <div class="alert alert-secondary d-flex flex-wrap align-items-center gap-2" data-test="provider-disabled">
    <i class="bi bi-power" />
    <span class="me-auto">{{ providers.name(provider) }} is disabled: it's left out of every search, watch check and job until it's enabled again.</span>
    <button v-if="st.allows('PUT /v1/providers/{provider}/disabled')" type="button" class="btn btn-sm btn-outline-primary" :disabled="action.busy.value" @click="enable">Enable</button>
    <template v-else>Ask an admin to enable it.</template>
  </div>
</template>

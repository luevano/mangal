<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { useAction } from '@/composables/useAction'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'
const { t } = useI18n()

// a disabled provider's page: why it shows nothing, and Enable for whoever may
const props = defineProps<{ provider: string }>()
const emit = defineEmits<{ enabled: [] }>()
const providers = useProviders()
const st = useStatus()
const action = useAction()

async function enable() {
  const r = await action.run(
    () =>
      ok(
        client.PUT('/v1/providers/{provider}/disabled', {
          params: { path: { provider: props.provider } },
          body: { disabled: false }
        })
      ).then(() => true),
    t('app.enabled', { name: providers.name(props.provider) })
  )
  if (!r) return
  await providers.reload()
  emit('enabled')
}
</script>

<template>
  <div
    class="alert alert-secondary d-flex flex-wrap align-items-center gap-2"
    data-test="provider-disabled"
  >
    <i class="bi bi-power" />
    <span class="me-auto">{{
      t('app.provider_disabled', { name: providers.name(provider) })
    }}</span>
    <button
      v-if="st.allows('PUT /v1/providers/{provider}/disabled')"
      type="button"
      class="btn btn-sm btn-outline-primary"
      :disabled="action.busy.value"
      @click="enable"
    >
      {{ t('app.enable') }}
    </button>
    <template v-else>{{ t('app.ask_enable') }}</template>
  </div>
</template>

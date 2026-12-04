<script setup lang="ts">
import client, { ok } from '@/api/client'
import { useAction } from '@/composables/useAction'
import { useStatus } from '@/stores/status'

// asks the site again for a provider's manga and its chapters, past the cache
// item: a menu's .dropdown-item instead of a button
const props = defineProps<{ provider: string; mangaId: string; item?: boolean }>()
const emit = defineEmits<{ refreshed: [] }>()
const st = useStatus()
const action = useAction()

async function refresh() {
  const params = { path: { provider: props.provider }, query: { manga_id: props.mangaId } }
  const r = await action.run(() => ok(client.POST('/v1/providers/{provider}/manga/refresh', { params })), 'Data refreshed from the site')
  if (r !== undefined) emit('refreshed')
}
</script>

<template>
  <button
    v-if="st.allows('POST /v1/providers/{provider}/manga/refresh')"
    type="button"
    :class="item ? 'dropdown-item' : 'btn btn-sm btn-outline-secondary'"
    data-test="refresh-data"
    title="Ask the site again for the manga and its chapters, past the cache"
    :disabled="action.busy.value"
    @click="refresh"
  >
    <i class="bi bi-arrow-repeat" :class="item ? 'me-2' : 'me-1'" />Refresh data
  </button>
</template>

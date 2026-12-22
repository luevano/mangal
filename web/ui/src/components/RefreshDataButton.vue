<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { refreshState, setRefreshing } from '@/composables/refreshing'
import { useAction } from '@/composables/useAction'
import { useStatus } from '@/stores/status'

// asks the site again for a provider's manga and its chapters, past the cache
// item: a menu's .dropdown-item instead of a button
const props = defineProps<{ provider: string; mangaId: string; item?: boolean }>()
const emit = defineEmits<{ refreshed: [] }>()
const st = useStatus()
const action = useAction()
const { t } = useI18n()

async function refresh() {
  const params = { path: { provider: props.provider }, query: { manga_id: props.mangaId } }
  const manga = { provider: props.provider, manga_id: props.mangaId }
  setRefreshing(manga, true)
  const r = await action.run(
    () => ok(client.POST('/v1/providers/{provider}/manga/refresh', { params })),
    t('provider_manga.refresh.done')
  )
  setRefreshing(manga, false, r !== undefined)
  if (r !== undefined) emit('refreshed')
}
</script>

<template>
  <button
    v-if="st.allows('POST /v1/providers/{provider}/manga/refresh')"
    type="button"
    :class="item ? 'dropdown-item' : 'btn btn-sm btn-outline-secondary'"
    data-test="refresh-data"
    :title="t('provider_manga.refresh.title')"
    :disabled="refreshState({ provider, manga_id: mangaId }).busy"
    @click="refresh"
  >
    <i class="bi bi-arrow-repeat" :class="item ? 'me-2' : 'me-1'" />{{
      t('provider_manga.refresh.button')
    }}
  </button>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useStatus } from '@/stores/status'
import { useWatching } from '@/stores/watching'

const { t } = useI18n()

// a manga menu's watch item: Watch (asked how) when it isn't watched, else Stop watching
const props = defineProps<{ provider: string; mangaId: string; watch?: number; title?: string }>()
const emit = defineEmits<{ changed: [] }>()
const st = useStatus()
const watching = useWatching()
const manga = () => ({
  provider: props.provider,
  mangaId: props.mangaId,
  title: props.title,
  changed: () => emit('changed')
})
</script>

<template>
  <button
    v-if="!watch && st.allows('POST /v1/watches')"
    class="opens dropdown-item"
    data-test="watch"
    @click="watching.start(manga())"
  >
    <i class="bi bi-eye me-2" />{{ t('watches.item.watch') }}
  </button>
  <button
    v-else-if="watch && st.allows('DELETE /v1/watches/{id}')"
    class="dropdown-item text-danger opens"
    data-test="unwatch"
    @click="watching.stop(watch, manga())"
  >
    <i class="bi bi-eye-slash me-2" />{{ t('watches.item.stop') }}
  </button>
</template>

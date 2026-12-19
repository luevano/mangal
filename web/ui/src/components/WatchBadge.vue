<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { watchStates, type WatchLike } from '@/composables/watchState'

// a manga's watch as a badge leading to it (when its id is known): "watched", or its first state when the page
// knows it (the library's watch summary)
const props = defineProps<{ id?: number; watch?: WatchLike; title?: string }>()
const { t } = useI18n()
const first = computed(() => (props.watch ? watchStates(props.watch)[0] : undefined))
</script>

<template>
  <component
    :is="id ? RouterLink : 'span'"
    :to="id ? { name: 'watch', params: { id } } : undefined"
    class="badge"
    :class="first?.cls ?? 'text-bg-primary'"
    :title="title"
    data-test="watch-badge"
    ><i class="bi bi-eye" />
    {{
      first ? t('watches.badge.state', { state: first.text }) : t('watches.badge.watched')
    }}</component
  >
</template>

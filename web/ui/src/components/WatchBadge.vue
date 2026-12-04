<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { Watch } from '@/api/schemas'

// a manga's watch as a badge leading to it: its state when the page knows it (the
// library's watch summary), else just watched
const props = defineProps<{ id: number; watch?: Pick<Watch, 'needs_relink' | 'relink_kind' | 'hold' | 'enabled'>; title?: string }>()
const label = computed(() => {
  const w = props.watch
  if (!w) return 'watched'
  if (w.needs_relink) return w.relink_kind === 'provider' ? 'watch needs a new provider' : 'watch needs a re-link'
  if (w.hold) return `watch on hold: ${w.hold}`
  return w.enabled ? 'watched' : 'watch paused'
})
const color = computed(() => (props.watch?.needs_relink ? 'text-bg-warning' : props.watch && (props.watch.hold || !props.watch.enabled) ? 'text-bg-secondary' : 'text-bg-primary'))
</script>

<template>
  <RouterLink :to="{ name: 'watch', params: { id } }" class="badge" :class="color" :title="title" data-test="watch-badge"><i class="bi bi-eye" /> {{ label }}</RouterLink>
</template>

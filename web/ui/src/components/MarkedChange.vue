<script setup lang="ts">
import { computed } from 'vue'
import { changed } from '@/composables/renames'

// to, the part that differs from from marked
const props = defineProps<{ from: string; to: string }>()
const parts = computed(() => changed(props.from, props.to))
</script>

<template>
  {{ parts[0] }}<mark class="px-0">{{ parts[1] }}</mark
  >{{ parts[2] }}
</template>

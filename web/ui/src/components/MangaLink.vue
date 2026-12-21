<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { mangaRoute } from '@/composables/mangaRoute'

// a manga's title leading to its page, the same rule everywhere: the library manga when it's
// in the library, else the provider's manga, else just the title
const props = defineProps<{
  title: string
  library?: number | null
  provider?: string
  mangaId?: string
}>()
const to = computed(() => mangaRoute(props.library, props.provider, props.mangaId))
</script>

<template>
  <RouterLink v-if="to" :to="to">{{ title }}</RouterLink>
  <span v-else>{{ title }}</span>
</template>

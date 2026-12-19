<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

// a manga's title leading to its page, the same rule everywhere: the library manga when it's
// in the library, else the provider's manga, else just the title
const props = defineProps<{
  title: string
  library?: number | null
  provider?: string
  mangaId?: string
}>()
const to = computed(() => {
  if (props.library) return { name: 'library-manga', params: { id: props.library } }
  if (props.provider && props.mangaId)
    return { name: 'provider-manga', params: { provider: props.provider, manga: props.mangaId } }
  return undefined
})
</script>

<template>
  <RouterLink v-if="to" :to="to">{{ title }}</RouterLink>
  <span v-else>{{ title }}</span>
</template>

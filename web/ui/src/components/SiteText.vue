<script setup lang="ts">
import { computed } from 'vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames } from '@/composables/format'
import { useProviders } from '@/stores/providers'

// a line naming sites (a dialog's title, a help text): each provider's and metadata site's
// name with its icon before it, a provider's id as its name
const props = defineProps<{ text: string }>()
const providers = useProviders()
const parts = computed(() => {
  const named = new Map<string, { source?: string; provider?: string }>()
  for (const p of providers.list) {
    named.set(p.name, { provider: p.id })
    named.set(p.id, { provider: p.id })
  }
  for (const [source, name] of Object.entries(sourceNames)) named.set(name, { source })
  const names = [...named.keys()]
    .sort((a, b) => b.length - a.length)
    .map((n) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  return props.text
    .split(new RegExp(`(?<![\\p{L}\\p{N}])(${names.join('|')})(?![\\p{L}\\p{N}])`, 'u'))
    .map((text) => ({ text: providers.name(text), site: named.get(text) }))
})
</script>

<template>
  <span
    ><template v-for="(p, i) in parts" :key="i"
      ><span v-if="p.site" class="text-nowrap"
        ><SiteIcon v-bind="p.site" class="me-1" />{{ p.text }}</span
      ><template v-else>{{ p.text }}</template></template
    ></span
  >
</template>

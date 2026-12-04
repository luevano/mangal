<script setup lang="ts">
import SiteIcon from '@/components/SiteIcon.vue'
import { useProviders } from '@/stores/providers'

// a provider as people know it: its icon and name, its id in the tooltip
defineProps<{ id: string; icon?: boolean }>()
const providers = useProviders()
</script>

<template>
  <span :title="id"><SiteIcon v-if="icon" :provider="id" /> {{ providers.name(id) }}</span>
</template>

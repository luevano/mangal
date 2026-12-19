<script setup lang="ts">
import { computed } from 'vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useProviders } from '@/stores/providers'

// a provider as people know it: its icon and name, its id in the tooltip; a disabled or
// uninstalled one greyed, saying so
const props = defineProps<{ id: string; icon?: boolean }>()
const providers = useProviders()
const off = computed(() => providers.offReason(props.id))
</script>

<template>
  <span :title="off ? `${id}: ${off}` : id" :class="{ 'text-secondary opacity-75': off }"
    ><SiteIcon v-if="icon" :provider="id" /> {{ providers.name(id)
    }}<small v-if="off" class="ms-1 fst-italic">({{ off }})</small></span
  >
</template>

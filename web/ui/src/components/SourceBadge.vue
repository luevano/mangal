<script setup lang="ts">
import { computed, useSlots } from 'vue'
import type { LibrarySource } from '@/api/schemas'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useProviders } from '@/stores/providers'

// a library manga's source, the same badge on every page: its provider's icon and name, ★
// for the current one (when there are several), yellow when the site lost it, dimmed with
// the reason when the provider is disabled or not installed; with items in its slot it's a menu
const props = defineProps<{ source: Pick<LibrarySource, 'provider' | 'manga_id' | 'title' | 'current' | 'gone'>; star?: boolean }>()
const providers = useProviders()
const slots = useSlots()
const off = computed(() => providers.offReason(props.source.provider))
const cls = computed(() => `badge ${props.source.gone ? 'text-bg-warning' : 'text-bg-secondary'} border-0${off.value ? ' opacity-50' : ''}`)
const title = computed(() => {
  const s = props.source
  return `${providers.name(s.provider)}: ${s.title ?? ''} (${s.manga_id})${s.current ? ', the current source' : ''}${s.gone ? ', not on the site any more' : ''}${off.value ? ` (${off.value})` : ''}`
})
</script>

<template>
  <DropMenu v-if="slots.default" :toggle-class="cls" :title="title" data-test="source">
    <template #toggle>
      <SiteIcon :provider="source.provider" /> {{ providers.name(source.provider) }}<small v-if="off" class="fst-italic fw-normal ms-1">{{ off }}</small><i v-if="star" class="bi bi-star-fill" title="current source" />
    </template>
    <slot />
  </DropMenu>
  <span v-else :class="cls" :title="title" data-test="source">
    <SiteIcon :provider="source.provider" /> {{ providers.name(source.provider) }}<small v-if="off" class="fst-italic fw-normal ms-1">{{ off }}</small><i v-if="star" class="bi bi-star-fill" title="current source" />
  </span>
</template>

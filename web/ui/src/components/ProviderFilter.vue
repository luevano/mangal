<script setup lang="ts">
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import TickList from '@/components/TickList.vue'
import { useProviders } from '@/stores/providers'
import { useSearchPicks } from '@/stores/searchPicks'

// the providers a search asks (useSearchPicks under storageKey), as a funnel menu like the
// lists' filters; ids: the ones to choose from (all installed by default)
const props = defineProps<{ storageKey: string; ids?: string[] }>()
const providers = useProviders()
const picks = useSearchPicks()
const among = computed(() => props.ids ?? providers.enabled.map((p) => p.id))
const on = computed(() => among.value.filter((id) => picks.isOn(props.storageKey, id)))
</script>

<template>
  <DropMenu toggle-class="btn btn-sm btn-outline-secondary" title="The providers searched" data-test="provider-filter">
    <template #toggle><i class="bi me-1" :class="on.length < among.length ? 'bi-funnel-fill' : 'bi-funnel'" />{{ on.length }}/{{ among.length }}</template>
    <TickList
      class="px-2 py-1 filter-menu"
      :options="among.map((id) => ({ value: id, label: providers.name(id) }))"
      :off="among.filter((id) => !on.includes(id))"
      @set="(off) => picks.set(storageKey, among.filter((id) => !off.includes(id)))"
    >
      <template #label="{ option }"><SiteIcon :provider="option.value" /> {{ option.label }}</template>
    </TickList>
  </DropMenu>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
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
    <div class="px-2 py-1" style="min-width: 14rem; max-height: 60vh; overflow: auto">
      <div class="d-flex gap-2 mb-1">
        <button type="button" class="btn btn-sm btn-link p-0" data-test="filter-all" @click="picks.set(storageKey, among)">All</button>
        <button type="button" class="btn btn-sm btn-link p-0" data-test="filter-none" @click="picks.set(storageKey, [])">None</button>
      </div>
      <label v-for="id in among" :key="id" class="form-check d-flex gap-2 mb-0 small">
        <input class="form-check-input" type="checkbox" :checked="picks.isOn(storageKey, id)" :data-test="`tick-${id}`" @change="picks.toggle(storageKey, id, among)" />
        <span class="form-check-label"><SiteIcon :provider="id" /> {{ providers.name(id) }}</span>
      </label>
    </div>
  </DropMenu>
</template>

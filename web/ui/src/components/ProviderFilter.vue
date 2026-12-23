<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TickList from '@/components/TickList.vue'
import { sourceNames } from '@/composables/format'
import { useProviderPicks } from '@/stores/searchPicks'
const { t } = useI18n()

// the providers a search asks (useSearchPicks under storageKey), a section of the search
// box's funnel like the filters' (SearchBar's picks); ids: the ones to choose from (every
// enabled one by default); sites: they are metadata sites
const props = defineProps<{ storageKey: string; ids?: string[]; sites?: boolean }>()
const p = useProviderPicks(
  () => props.storageKey,
  () => props.ids
)
const siteName = (id: string) => sourceNames[id] ?? id
</script>

<template>
  <div data-test="provider-filter">
    <h6 class="dropdown-header px-0">{{ t(sites ? 'covers.add.sites' : 'app.providers') }}</h6>
    <TickList
      :options="
        p.among.value.map((id) =>
          sites
            ? { value: id, label: siteName(id), source: id }
            : { value: id, label: p.name(id), provider: id }
        )
      "
      :off="p.among.value.filter((id) => !p.on.value.includes(id))"
      @set="(off) => p.set(p.among.value.filter((id) => !off.includes(id)))"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import MultiSearch from '@/components/MultiSearch.vue'
import { useProviders } from '@/stores/providers'

// a provider's manga for a form (Move, Retitle, Re-link, Add a watch): the provider, then its
// manga id, or the standard search of that provider (a result picked fills the id; the text
// searched is sent as the query when none is picked); `current` adds a "" choice with that
// label, currentId the provider it stands for (searched then)
export interface ProviderManga {
  provider: string
  manga_id: string
  query: string
}
const model = defineModel<ProviderManga>({ required: true })
const props = defineProps<{ current?: string; currentId?: string; queryPlaceholder?: string }>()
const providers = useProviders()
const searched = computed(() => model.value.provider || props.currentId || '')
</script>

<template>
  <label class="form-label small mb-0">Provider</label>
  <select v-model="model.provider" class="form-select form-select-sm mb-2" data-test="pm-provider">
    <option v-if="current" value="">{{ current }}</option>
    <option v-for="p in providers.enabled" :key="p.id" :value="p.id">{{ p.name }}</option>
  </select>
  <label class="form-label small mb-0">Manga id</label>
  <input v-model.trim="model.manga_id" class="form-control form-control-sm mb-2" placeholder="the provider's manga id" data-test="pm-id" />
  <template v-if="searched">
    <label class="form-label small mb-0">or a search</label>
    <MultiSearch
      :key="searched"
      storage-key="mangal.pm.providers"
      :only="searched"
      small
      :query="model.query"
      :placeholder="queryPlaceholder"
      :picked="`${searched}/${model.manga_id}`"
      data-test="pm-query"
      @input="(q) => (model.query = q.trim())"
      @pick="(_, m) => (model.manga_id = m.id)"
    />
  </template>
</template>

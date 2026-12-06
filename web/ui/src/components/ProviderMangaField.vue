<script setup lang="ts">
import { useProviders } from '@/stores/providers'

// a provider's manga for a form (Move, Retitle, Re-link, Add a watch): the provider, then its
// manga id or a search; `current` adds a "" choice with that label
export interface ProviderManga {
  provider: string
  manga_id: string
  query: string
}
const model = defineModel<ProviderManga>({ required: true })
defineProps<{ current?: string; queryPlaceholder?: string }>()
const providers = useProviders()
</script>

<template>
  <label class="form-label small mb-0">Provider</label>
  <select v-model="model.provider" class="form-select form-select-sm mb-2" data-test="pm-provider">
    <option v-if="current" value="">{{ current }}</option>
    <option v-for="p in providers.enabled" :key="p.id" :value="p.id">{{ p.name }}</option>
  </select>
  <label class="form-label small mb-0">Manga id</label>
  <input v-model.trim="model.manga_id" class="form-control form-control-sm mb-2" placeholder="the provider's manga id" data-test="pm-id" />
  <label class="form-label small mb-0">or a search</label>
  <input v-model.trim="model.query" class="form-control form-control-sm mb-2" :placeholder="queryPlaceholder" data-test="pm-query" />
</template>

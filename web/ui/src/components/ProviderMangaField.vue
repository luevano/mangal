<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import MultiSearch from '@/components/MultiSearch.vue'
import ProviderPicker from '@/components/ProviderPicker.vue'

// a provider's manga for a form (Move, Retitle, Re-link, Add a watch): the provider, then its
// manga id, or the standard search of that provider (a result picked fills the id; the text
// searched is sent as the query when none is picked); `current` adds a "" choice with that
// label, currentId the provider it stands for (searched then); title: the manga's, the search
// starts with it (and searches once a provider is picked, as the other provider searches do)
export interface ProviderManga {
  provider: string
  manga_id: string
  query: string
}
const { t } = useI18n()
const model = defineModel<ProviderManga>({ required: true })
const props = defineProps<{
  current?: string
  currentId?: string
  queryPlaceholder?: string
  title?: string
}>()
if (props.title) model.value.query = props.title
const searched = computed(() => model.value.provider || props.currentId || '')
</script>

<template>
  <label class="form-label small mb-0">{{ t('common.provider') }}</label>
  <ProviderPicker v-model="model.provider" class="mb-2" :current="current" test="pm-provider" />
  <label class="form-label small mb-0">{{ t('provider_manga.field.manga_id') }}</label>
  <input
    v-model.trim="model.manga_id"
    class="form-control form-control-sm mb-2"
    :placeholder="t('provider_manga.field.manga_id_placeholder')"
    data-test="pm-id"
  />
  <template v-if="searched">
    <label class="form-label small mb-0">{{ t('provider_manga.field.or_search') }}</label>
    <MultiSearch
      :key="searched"
      storage-key="mangal.pm.providers"
      :only="searched"
      small
      :query="model.query"
      :placeholder="queryPlaceholder ?? title"
      :picked="`${searched}/${model.manga_id}`"
      data-test="pm-query"
      @input="(q) => (model.query = q.trim())"
      @pick="(_, m) => (model.manga_id = m.id)"
    />
  </template>
</template>

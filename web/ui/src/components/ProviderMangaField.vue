<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import MultiSearch from '@/components/MultiSearch.vue'
import NoteBox from '@/components/NoteBox.vue'
import { useProviders } from '@/stores/providers'

// a provider's manga for a form (Change provider, Retitle, Re-link, Add a watch), the same in
// all: the providers' search, all at once or one alone (its line's 🔍), and a result; or the
// manga's id on one of them. current: the one in use now, marked in the results and not
// pickable again (currentPickable: it is); another manga of its provider warns
export interface ProviderManga {
  provider: string
  manga_id: string
}
const { t } = useI18n()
const model = defineModel<ProviderManga>({ required: true })
const props = defineProps<{
  current?: ProviderManga
  currentPickable?: boolean
  title?: string
}>()
const providers = useProviders()
void providers.load()
const group = useId()
const samePlace = computed(
  () =>
    !!model.value.manga_id &&
    model.value.provider === props.current?.provider &&
    model.value.manga_id !== props.current.manga_id
)
</script>

<template>
  <div data-test="pm-query">
    <MultiSearch
      small
      :query="title"
      :picked="`${model.provider}/${model.manga_id}`"
      :current="current && `${current.provider}/${current.manga_id}`"
      :current-off="!currentPickable"
      @pick="(provider, m) => (model = { provider, manga_id: m.id })"
    />
    <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
      <label class="small text-secondary text-nowrap" :for="`${group}-provider`">{{
        t('provider_manga.field.or_id')
      }}</label>
      <select
        :id="`${group}-provider`"
        class="form-select form-select-sm w-auto"
        :value="model.provider"
        data-test="pm-provider"
        @change="model = { provider: ($event.target as HTMLSelectElement).value, manga_id: '' }"
      >
        <option value="" disabled>{{ t('common.provider') }}</option>
        <option v-for="p in providers.enabled" :key="p.id" :value="p.id">{{ p.name }}</option>
      </select>
      <input
        v-model.trim="model.manga_id"
        class="form-control form-control-sm flex-grow-1 w-auto"
        :aria-label="t('provider_manga.field.manga_id_placeholder')"
        :placeholder="t('provider_manga.field.manga_id_placeholder')"
        :disabled="!model.provider"
        data-test="pm-id"
      />
    </div>
    <NoteBox v-if="samePlace" data-test="pm-same-provider">
      {{ t('provider_manga.field.same_provider', { provider: providers.name(model.provider) }) }}
    </NoteBox>
  </div>
</template>

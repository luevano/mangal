<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import MultiSearch from '@/components/MultiSearch.vue'
import PickBox from '@/components/PickBox.vue'
import ProviderName from '@/components/ProviderName.vue'
import { useProviders } from '@/stores/providers'

// a provider's manga for a form (Move, Retitle, Re-link, Add a watch): the enabled providers as
// boxes, then the picked one's standard search, or the manga's id there (a result picked fills the id; the text
// searched is sent as the query when none is picked); `current` adds a "" choice with that
// label, currentId the provider it stands for (searched then, its own box left out); title: the manga's, the search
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
const providers = useProviders()
void providers.load()
const group = useId()
const listed = computed(() =>
  providers.enabled.filter((p) => !props.current || p.id !== props.currentId)
)
// another provider's id means nothing there
function pick(id: string) {
  model.value.provider = id
  model.value.manga_id = ''
}
</script>

<template>
  <div class="d-flex flex-wrap gap-1 mb-3" role="radiogroup" :aria-label="t('common.provider')">
    <PickBox
      v-if="current"
      :group="group"
      :checked="!model.provider"
      data-test="pm-provider-current"
      @pick="pick('')"
      ><ProviderName v-if="currentId" :id="currentId" icon class="me-1" /><span
        :class="{ 'text-secondary ms-2': currentId }"
        >{{ current }}</span
      ></PickBox
    >
    <PickBox
      v-for="p in listed"
      :key="p.id"
      :group="group"
      :checked="model.provider === p.id"
      :data-test="`pm-provider-${p.id}`"
      @pick="pick(p.id)"
      ><ProviderName :id="p.id" icon
    /></PickBox>
  </div>
  <MultiSearch
    v-if="searched"
    :key="searched"
    :only="searched"
    small
    :query="model.query"
    :placeholder="queryPlaceholder ?? title"
    :picked="`${searched}/${model.manga_id}`"
    data-test="pm-query"
    @input="(q) => (model.query = q.trim())"
    @pick="(_, m) => (model.manga_id = m.id)"
  />
  <div v-if="searched" class="d-flex align-items-center gap-2 mb-2">
    <label class="small text-secondary text-nowrap" :for="`${group}-id`">{{
      t('provider_manga.field.or_id')
    }}</label>
    <input
      :id="`${group}-id`"
      v-model.trim="model.manga_id"
      class="form-control form-control-sm"
      :placeholder="t('provider_manga.field.manga_id_placeholder')"
      data-test="pm-id"
    />
  </div>
</template>

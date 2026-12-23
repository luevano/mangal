<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import MultiSearch from '@/components/MultiSearch.vue'
import PickBox from '@/components/PickBox.vue'
import ProviderName from '@/components/ProviderName.vue'
import { useProviders } from '@/stores/providers'

// a provider's manga for a form (Change provider, Retitle, Re-link, Add a watch), the same in
// all: the enabled providers as boxes, none picked; a pick searches it for the title at once,
// then a result, or the manga's id there. current: the one in use now, marked in the results
// and not pickable again (currentPickable: it is); another manga of its provider warns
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
// another provider's id means nothing there
function pick(id: string) {
  model.value.provider = id
  model.value.manga_id = ''
}
</script>

<template>
  <div class="d-flex flex-wrap gap-1 mb-3" role="radiogroup" :aria-label="t('common.provider')">
    <PickBox
      v-for="p in providers.enabled"
      :key="p.id"
      :group="group"
      :checked="model.provider === p.id"
      :data-test="`pm-provider-${p.id}`"
      @pick="pick(p.id)"
      ><ProviderName :id="p.id"
    /></PickBox>
  </div>
  <p v-if="!model.provider" class="small text-secondary" data-test="pm-hint">
    {{
      t(title ? 'provider_manga.field.pick_provider' : 'provider_manga.field.pick_provider_first')
    }}
  </p>
  <UnfoldBox :open="!!model.provider"
    ><div data-test="pm-query">
      <MultiSearch
        :key="model.provider"
        :only="model.provider"
        small
        :query="title"
        :picked="`${model.provider}/${model.manga_id}`"
        :current="current && `${current.provider}/${current.manga_id}`"
        :current-off="!currentPickable"
        @search="model.manga_id = ''"
        @pick="(_, m) => (model.manga_id = m.id)"
      />
      <div class="d-flex align-items-center gap-2 mb-2">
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
      <div
        v-if="samePlace"
        class="alert alert-warning py-1 small mb-2"
        data-test="pm-same-provider"
      >
        {{ t('provider_manga.field.same_provider', { provider: providers.name(model.provider) }) }}
      </div>
    </div></UnfoldBox
  >
</template>

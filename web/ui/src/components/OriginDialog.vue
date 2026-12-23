<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive, watch as whenChanged } from 'vue'
import { change } from '@/api/changes'
import LeftOutNote from '@/components/LeftOutNote.vue'
import FormModal from '@/components/FormModal.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import SiteText from '@/components/SiteText.vue'
import { useStatus } from '@/stores/status'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()

// sets the site manga of a library manga's chapters from a provider (mangal library
// origin): the paths, else those without a manga id. The manga is picked from a search of
// that provider (the title, run when it opens) or typed as an id; the site can also be
// asked for each chapter's (library ids), where it can tell.
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  provider: string
  paths?: string[]
  leftOut?: string
}>()
const emit = defineEmits<{ close: [] }>()
const plan = usePlan()
const st = useStatus()

const form = reactive({ manga_id: '', picked: '' })
whenChanged(
  () => props.open,
  () => Object.assign(form, { manga_id: '', picked: '' })
)
const what = computed(() =>
  props.paths?.length
    ? t('library.origin.what_n', props.paths.length)
    : t('library.origin.what_none')
)

const providers = useProviders()

function submit() {
  const body: Record<string, unknown> = { provider: props.provider, manga_id: form.manga_id }
  // a picked manga isn't asked of the site again
  if (form.picked) body.title = form.picked
  if (props.paths?.length) body.paths = props.paths
  plan.open({
    close: () => emit('close'),
    title: t('library.origin.set_title', {
      provider: providers.name(props.provider),
      what: what.value,
      title: props.title
    }),
    verb: t('plan.verb.set'),
    run: change('POST', `/library/mangas/${props.manga}/origin`, body)
  })
}

function lookUp() {
  plan.open({
    close: () => emit('close'),
    title: t('library.origin.look_up_title', {
      provider: providers.name(props.provider),
      title: props.title
    }),
    verb: t('plan.verb.look_up'),
    run: change('POST', '/library/ids', { manga: props.manga, providers: [props.provider] })
  })
}
</script>

<template>
  <FormModal
    :title="t('library.origin.title', { title })"
    :open="open"
    :submit-text="t('library.plan_submit')"
    :disabled="!form.manga_id"
    size="medium"
    tall
    @close="emit('close')"
    @submit="submit"
  >
    <p class="small text-secondary">
      <SiteText :text="t('library.origin.help', { provider: providers.name(provider), what })" />
    </p>
    <LeftOutNote :text="leftOut" />
    <MultiSearch
      :query="title"
      :only="provider"
      :picked="`${provider}/${form.manga_id}`"
      @pick="(_p, m) => Object.assign(form, { manga_id: m.id, picked: m.title })"
    />
    <label class="form-label small mb-0">{{ t('library.origin.manga_id') }}</label>
    <input
      v-model.trim="form.manga_id"
      class="form-control form-control-sm mb-2"
      :placeholder="t('library.origin.id_placeholder')"
      data-test="origin-id"
      @input="form.picked = ''"
    />
    <button
      v-if="st.allows('POST /v1/library/ids')"
      type="button"
      class="opens btn btn-sm btn-outline-secondary"
      :title="t('library.origin.look_up_tip', { provider: providers.name(provider) })"
      data-test="origin-look-up"
      @click="lookUp"
    >
      {{ t('library.origin.look_up') }}
    </button>
  </FormModal>
</template>

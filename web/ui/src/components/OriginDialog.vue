<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive, watch as whenChanged } from 'vue'
import { change } from '@/api/changes'
import FormModal from '@/components/FormModal.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import { useStatus } from '@/stores/status'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()

// sets the site manga of a library manga's chapters from a provider (mangal library
// origin): the paths, else those without a manga id. The manga is picked from a search of
// that provider (the title, run when it opens) or typed as an id; the site can also be
// asked for each chapter's (library ids), where it can tell.
const props = defineProps<{ open: boolean; manga: number; title: string; provider: string; paths?: string[] }>()
const emit = defineEmits<{ close: [] }>()
const plan = usePlan()
const st = useStatus()

const form = reactive({ manga_id: '', picked: '' })
whenChanged(
  () => props.open,
  () => Object.assign(form, { manga_id: '', picked: '' })
)
const what = computed(() => (props.paths?.length ? `${props.paths.length} chapter${props.paths.length === 1 ? '' : 's'}` : 'the chapters without a manga id'))

const providers = useProviders()

function submit() {
  const body: Record<string, unknown> = { provider: props.provider, manga_id: form.manga_id }
  // a picked manga isn't asked of the site again
  if (form.picked) body.title = form.picked
  if (props.paths?.length) body.paths = props.paths
  emit('close')
  plan.open({ title: `Set the ${providers.name(props.provider)} manga of ${what.value} of ${props.title}`, verb: t('plan.verb.set'), run: change('POST', `/library/mangas/${props.manga}/origin`, body) })
}

function lookUp() {
  emit('close')
  plan.open({ title: `Look up the ${providers.name(props.provider)} manga ids of ${props.title}`, verb: t('plan.verb.look_up'), run: change('POST', '/library/ids', { manga: props.manga, providers: [props.provider] }) })
}
</script>

<template>
  <FormModal :title="`Set provider manga: ${title}`" :open="open" submit-text="Plan" :disabled="!form.manga_id" size="lg" @close="emit('close')" @submit="submit">
    <p class="small text-secondary">
      The {{ providers.name(provider) }} manga {{ what }} came from: only their records change (no provider added, nothing moved, no watch touched), library undo reverts it.
    </p>
    <MultiSearch
      storage-key="mangal.origin.providers"
      :query="title"
      :only="provider"
      :picked="`${provider}/${form.manga_id}`"
      @pick="(_p, m) => Object.assign(form, { manga_id: m.id, picked: m.title })"
    />
    <label class="form-label small mb-0">Manga id</label>
    <input v-model.trim="form.manga_id" class="form-control form-control-sm mb-2" placeholder="the site's manga id" data-test="origin-id" @input="form.picked = ''" />
    <button v-if="st.allows('POST /v1/library/ids')" type="button" class="opens btn btn-sm btn-link px-0" :title="`Ask ${providers.name(provider)} for each chapter's manga, where it can tell`" data-test="origin-look-up" @click="lookUp">
      Look up ids
    </button>
  </FormModal>
</template>

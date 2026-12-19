<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import type { FillRequest } from '@/api/schemas'
import { fillSpec } from '@/composables/fill'
import FormModal from '@/components/FormModal.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import ProviderPicker from '@/components/ProviderPicker.vue'
import { usePlan } from '@/stores/plan'

// gets a provider manga's unavailable chapters from another provider: pick where from, then
// the plan dialog shows what it gets and starts the job
const props = defineProps<{ open: boolean; provider: string; mangaId: string; title: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const form = reactive({ from: '', from_manga_id: '', chapters: '' })

function body(): FillRequest {
  const b: FillRequest = { manga_id: props.mangaId, from: form.from }
  if (form.from_manga_id) b.from_manga_id = form.from_manga_id
  if (form.chapters) b.chapters = form.chapters
  return b
}

function submit() {
  emit('close')
  usePlan().open(fillSpec(props.provider, body, props.title))
}
</script>

<template>
  <FormModal
    :title="t('fill.title')"
    :open="open"
    :submit-text="t('fill.plan')"
    :disabled="!form.from"
    size="lg"
    @close="emit('close')"
    @submit="submit"
  >
    <p class="small text-secondary">{{ t('fill.help', { title }) }}</p>
    <MultiSearch
      storage-key="mangal.fill.providers"
      :query="title"
      :exclude="provider"
      :picked="`${form.from}/${form.from_manga_id}`"
      @pick="(p, m) => Object.assign(form, { from: p, from_manga_id: m.id })"
    />
    <label class="form-label small mb-0">{{ t('common.provider') }}</label>
    <ProviderPicker v-model="form.from" class="mb-2" :exclude="provider" test="fill-from" />
    <label class="form-label small mb-0">{{ t('fill.manga_id') }}</label>
    <input
      v-model.trim="form.from_manga_id"
      class="form-control form-control-sm mb-2"
      :placeholder="t('fill.manga_id_placeholder')"
    />
    <label class="form-label small mb-0">{{ t('fill.chapters') }}</label>
    <input
      v-model.trim="form.chapters"
      class="form-control form-control-sm"
      :placeholder="t('fill.chapters_placeholder')"
    />
  </FormModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import type { VolumeChapterRef, VolumeList } from '@/api/schemas'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import FormModal from '@/components/FormModal.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { useAction } from '@/composables/useAction'
import { numberRanges } from '@/composables/leftOut'

const { t } = useI18n()

// the volume of the ticked chapters, by hand: a number, none, or whatever a lookup or their
// download says again. Nothing moves
const props = defineProps<{
  open: boolean
  manga: number
  chapters: VolumeChapterRef[]
  now?: number
}>()
const emit = defineEmits<{ close: []; saved: [list: VolumeList] }>()
const action = useAction()
const how = ref('volume')
const volume = ref<number | ''>('')
watch(
  () => props.open,
  (open) => {
    how.value = 'volume'
    if (open) volume.value = props.now || ''
  },
  { immediate: true }
)
const choices = computed(() => [
  { value: 'volume', label: t('volumes.set.number') },
  { value: 'none', label: t('volumes.set.none') },
  { value: 'auto', label: t('volumes.set.auto'), help: t('volumes.set.auto_help') }
])
async function save() {
  const list = await action.run(
    () =>
      ok(
        client.POST('/v1/library/mangas/{id}/volumes/tag', {
          params: { path: { id: props.manga } },
          body: {
            chapters: props.chapters,
            volume:
              how.value === 'auto' ? undefined : how.value === 'none' ? 0 : Number(volume.value)
          }
        })
      ),
    t('volumes.set.saved')
  )
  if (list) emit('saved', list)
}
</script>

<template>
  <FormModal
    :title="
      t(
        'volumes.set.title',
        { chapters: numberRanges(chapters.map((c) => c.number)) },
        chapters.length
      )
    "
    :open="open"
    :submit-text="t('plan.verb.set')"
    :disabled="how === 'volume' && !(Number(volume) > 0)"
    :busy="action.busy.value"
    data-test="set-volume"
    @close="emit('close')"
    @submit="save"
  >
    <ChoiceBoxes v-model="how" :choices="choices" test="set-volume-how" />
    <UnfoldBox :open="how === 'volume'">
      <input
        v-model="volume"
        type="number"
        min="0.1"
        step="any"
        class="form-control form-control-sm mt-2"
        :aria-label="t('volumes.set.number')"
        :placeholder="t('volumes.set.placeholder')"
        data-test="set-volume-number"
      />
    </UnfoldBox>
    <div class="small text-secondary mt-2">{{ t('volumes.set.note') }}</div>
  </FormModal>
</template>

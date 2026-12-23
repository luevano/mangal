<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'

const { t } = useI18n()

// a volume file itself: its format, where its chapters' own files go, the cover next to it; for
// one made by hand and for the automatic ones
interface VolumeFile {
  format: string
  pack: boolean
  cover_file: boolean
}
const model = defineModel<VolumeFile>({ required: true })
defineProps<{ idPrefix: string }>()

const FORMATS = ['CBZ', 'ZIP', 'EPUB', 'PDF', 'TAR', 'TARGZ']
const packable = computed(() => ['CBZ', 'ZIP'].includes(model.value.format))
const set = (v: Partial<VolumeFile>) => (model.value = { ...model.value, ...v })
watch(packable, (p) => p || set({ pack: false }))
const keeps = computed(() => [
  { value: false, label: t('volumes.layout.keep'), help: t('volumes.layout.keep_help') },
  {
    value: true,
    label: t('volumes.layout.pack'),
    help: packable.value ? t('volumes.layout.pack_help') : t('volumes.layout.pack_formats'),
    disabled: !packable.value
  }
])
</script>

<template>
  <div>
    <label class="small me-2" :for="`${idPrefix}-format`">{{ t('volumes.layout.format') }}</label>
    <select
      :id="`${idPrefix}-format`"
      :value="model.format"
      class="form-select form-select-sm d-inline-block w-auto mb-2"
      data-test="layout-format"
      @change="set({ format: ($event.target as HTMLSelectElement).value })"
    >
      <option v-for="f in FORMATS" :key="f">{{ f }}</option>
    </select>
    <div class="small mb-1">{{ t('volumes.layout.chapter_files') }}</div>
    <ChoiceBoxes
      :model-value="model.pack"
      :choices="keeps"
      test="layout-pack"
      columns
      @update:model-value="(pack) => set({ pack: !!pack })"
    />
    <div class="form-check small mt-2">
      <input
        :id="`${idPrefix}-cover-file`"
        class="form-check-input"
        type="checkbox"
        :checked="model.cover_file"
        @change="set({ cover_file: ($event.target as HTMLInputElement).checked })"
      />
      <label class="form-check-label" :for="`${idPrefix}-cover-file`">{{
        t('volumes.layout.cover_file')
      }}</label>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import InfoTip from '@/components/InfoTip.vue'
import { validChapters } from '@/composables/chapterRange'

// which chapters, typed: 1, 5-6, 10, 11- (its ⓘ says how), red while it isn't a selection.
// Attributes go to the input
defineOptions({ inheritAttrs: false })
defineProps<{ placeholder?: string }>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()
const bad = computed(() => !!model.value.trim() && !validChapters(model.value))
</script>

<template>
  <span class="d-inline-flex align-items-center gap-2 mw-100">
    <input
      v-model.trim="model"
      class="form-control form-control-sm"
      :class="{ 'is-invalid': bad }"
      :placeholder="placeholder ?? t('chapters_field.placeholder')"
      :title="t('chapters_field.help')"
      :aria-label="t('chapters_field.label')"
      :aria-invalid="bad"
      autocomplete="off"
      v-bind="$attrs"
    />
    <InfoTip :text="t('chapters_field.help')" />
  </span>
</template>

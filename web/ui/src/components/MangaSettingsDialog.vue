<script lang="ts">
export type SettingsSection =
  'provider' | 'bindings' | 'watch' | 'ahead' | 'folder' | 'volumes' | 'processing' | 'remove'
// what can be done to a library manga: the Settings menu's item and its section's button here
export interface MangaAction {
  key: string
  section: SettingsSection
  icon: string
  label: string
  tip?: string
  danger?: boolean
  // only here, not in the menu (the page has it elsewhere)
  settingsOnly?: boolean
  run: () => void
}
</script>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FormSection from '@/components/FormSection.vue'
import ModalShell from '@/components/ModalShell.vue'

// every setting of a library manga by section: what it is now (a slot each), its buttons
// opening the form or plan that changes it, over this one
const props = defineProps<{ open: boolean; title: string; actions: MangaAction[] }>()
defineEmits<{ close: [] }>()
const slots = defineSlots<Partial<Record<SettingsSection, () => unknown>>>()
const { t } = useI18n()
const ICONS: Record<SettingsSection, string> = {
  provider: 'bi-broadcast',
  bindings: 'bi-link-45deg',
  watch: 'bi-eye',
  ahead: 'bi-cloud-download',
  folder: 'bi-folder2',
  volumes: 'bi-journal-bookmark',
  processing: 'bi-sliders',
  remove: 'bi-trash'
}
const sections = computed(() =>
  (Object.keys(ICONS) as SettingsSection[])
    .map((key) => ({ key, actions: props.actions.filter((a) => a.section === key) }))
    .filter((s) => s.actions.length || slots[s.key])
)
</script>

<template>
  <ModalShell
    :title="t('library.settings.title', { title })"
    :open="open"
    size="medium"
    dismissable
    data-test="manga-settings"
    @close="$emit('close')"
  >
    <FormSection
      v-for="s in sections"
      :key="s.key"
      :icon="ICONS[s.key]"
      :title="t(`library.settings.${s.key}`)"
      :data-test="`settings-${s.key}`"
    >
      <template #side>
        <button
          v-for="a in s.actions"
          :key="a.key"
          type="button"
          class="opens btn btn-sm py-0"
          :class="a.danger ? 'btn-outline-danger' : 'btn-outline-secondary'"
          :title="a.tip"
          :data-test="`settings-${a.key}`"
          @click="a.run()"
        >
          <i class="bi me-1" :class="a.icon" />{{ a.label }}
        </button>
      </template>
      <div v-if="slots[s.key]" class="d-flex flex-wrap align-items-center gap-1 small">
        <slot :name="s.key" />
      </div>
    </FormSection>
  </ModalShell>
</template>

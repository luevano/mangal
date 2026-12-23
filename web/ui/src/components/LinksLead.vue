<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DropMenu from '@/components/DropMenu.vue'

// whose metadata ids these are, before the first: with bindable a menu for all of them at once
// (the search on every site); hovering it marks the outline around the group (MangaHeader)
const props = defineProps<{ scope: 'library' | 'online'; title?: string; bindable?: boolean }>()
defineEmits<{ bind: [] }>()
const { t } = useI18n()
const icon = computed(() => (props.scope === 'library' ? 'bi-collection' : 'bi-globe2'))
const tip = computed(() => t(`metadata.scope.${props.scope}`, { title: props.title ?? '' }))
</script>

<template>
  <DropMenu
    v-if="bindable"
    class="links-lead"
    toggle-class="badge border-0 bg-transparent text-secondary links-lead-toggle"
    :caret="false"
    :title="tip"
    :toggle-label="tip"
    :toggle-test="`links-scope-${scope}`"
  >
    <template #toggle><i class="bi" :class="icon" /></template>
    <button class="opens dropdown-item" data-test="bind-any" @click="$emit('bind')">
      <i class="bi bi-arrow-repeat me-2" />{{ t('metadata.bind.rebind_all') }}
    </button>
  </DropMenu>
  <i
    v-else
    class="bi text-secondary align-self-center"
    :class="icon"
    :title="tip"
    :data-test="`links-scope-${scope}`"
  />
</template>

<style scoped>
.links-lead :deep(.links-lead-toggle) {
  font-size: 0.875rem;
  padding: 0.125rem 0.25rem;
}
.links-lead :deep(.links-lead-toggle:is(:hover, :focus-visible, [aria-expanded='true'])) {
  color: var(--mg-accent) !important;
}
</style>

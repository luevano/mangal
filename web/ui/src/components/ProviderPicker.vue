<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import ProviderName from '@/components/ProviderName.vue'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()

// a provider for a form, picked from the enabled ones with their icons (a native select
// can't show them); current: a "" choice with that label; exclude: one left out; test: the
// toggle's data-test, each choice's is test-<id>
const model = defineModel<string>({ required: true })
const props = defineProps<{ current?: string; exclude?: string; test?: string }>()
const providers = useProviders()
const listed = computed(() => providers.enabled.filter((p) => p.id !== props.exclude))
</script>

<template>
  <DropMenu
    class="w-100 flex-column provider-picker"
    toggle-class="form-select form-select-sm text-start"
    :caret="false"
    :toggle-label="t('common.provider')"
    :toggle-test="test"
    menu-class="w-100"
  >
    <template #toggle>
      <ProviderName v-if="model" :id="model" icon />
      <template v-else>{{ current ?? '' }}&nbsp;</template>
    </template>
    <button
      v-if="current"
      type="button"
      class="dropdown-item"
      :class="{ active: !model }"
      @click="model = ''"
    >
      {{ current }}
    </button>
    <button
      v-for="p in listed"
      :key="p.id"
      type="button"
      class="dropdown-item"
      :class="{ active: model === p.id }"
      :data-test="test && `${test}-${p.id}`"
      @click="model = p.id"
    >
      <ProviderName :id="p.id" icon />
    </button>
  </DropMenu>
</template>

<style scoped>
/* in the flow: a dialog's scrolling body would clip it */
.provider-picker :deep(.dropdown-menu) {
  position: static;
  max-height: 50vh;
  overflow-y: auto;
}
</style>

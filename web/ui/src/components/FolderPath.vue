<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { vClickNotSelect } from '@/composables/clickNotSelect'
import CopyButton from './CopyButton.vue'
import FileChip from './FileChip.vue'

// a folder by its path in the download directory (short); a click shows the whole one, which
// the button copies
const props = defineProps<{ path: string; short?: string }>()
const { t } = useI18n()
const full = ref(false)
const shown = computed(() => (full.value ? props.path : (props.short ?? props.path)))
</script>

<template>
  <span>
    <FileChip
      v-if="short && short !== path"
      v-click-not-select
      :path="shown"
      role="button"
      tabindex="0"
      :title="path"
      :aria-expanded="full"
      @click="full = !full"
      @keydown.enter="full = !full"
    /><FileChip v-else :path="path" />
    <CopyButton class="ms-1" :text="path" :label="t('plan.fetch.copy_path')" />
  </span>
</template>

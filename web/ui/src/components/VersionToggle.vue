<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// a chapter row's other versions shown or hidden (MANGA-102): the chevron and how many, so
// they're seen even collapsed
defineProps<{ count: number; open: boolean; controls: string }>()
defineEmits<{ toggle: [] }>()
const { t } = useI18n()
</script>

<template>
  <button
    type="button"
    class="version-toggle btn btn-sm btn-link py-0 px-1 text-decoration-none text-nowrap"
    :aria-expanded="open"
    :aria-controls="controls"
    :title="t(open ? 'library.versions.hide' : 'library.versions.show')"
    data-test="version-toggle"
    @click="$emit('toggle')"
  >
    <i class="bi" :class="open ? 'bi-chevron-down' : 'bi-chevron-right'" /><span
      class="badge rounded-pill bg-primary-subtle text-primary-emphasis ms-1"
      data-test="version-count"
      >{{ t('library.versions.count', { n: count }, count) }}</span
    >
  </button>
</template>

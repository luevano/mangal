<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'

// on a chapter that's in its volume's file, in the chapters' and the volumes' lists
// (icon: only that)
defineProps<{ volume?: number; icon?: boolean }>()
const { t } = useI18n()
</script>

<template>
  <span
    class="badge text-bg-light border ms-1 fw-normal"
    :title="volume ? t('volumes.in_file_of', { n: num(volume) }) : t('volumes.in_file_tip')"
    data-test="in-file"
    ><i class="bi bi-journal-bookmark" /><template v-if="!icon"
      >&#32;{{ t('volumes.in_file') }}</template
    ></span
  >
</template>

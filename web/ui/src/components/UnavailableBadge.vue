<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// why the provider can't give the chapter (external, needs a subscription), by its title
defineProps<{ reason: string }>()
const { t } = useI18n()
</script>

<template>
  <span
    class="badge text-bg-warning ms-1"
    :title="t('library.chapters.unavailable_tip', { reason })"
    data-test="unavailable"
    ><i class="bi bi-lock" />{{ reason }}</span
  >
</template>

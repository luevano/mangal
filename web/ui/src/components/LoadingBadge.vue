<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// something being loaded, in a row of buttons or names: a chapter list's first load, a
// provider's search (text: its word)
defineProps<{ text?: string }>()
const { t } = useI18n()
</script>

<template>
  <span class="badge text-bg-light border align-self-center"
    ><span class="spinner-border spinner-border-sm" aria-hidden="true" />{{
      text ?? t('common.loading')
    }}</span
  >
</template>

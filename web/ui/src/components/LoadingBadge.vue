<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// a chapter list's first load, in its row of buttons: nothing shows where the table will
const { t } = useI18n()
</script>

<template>
  <span class="badge text-bg-light border align-self-center"
    ><span class="spinner-border spinner-border-sm" aria-hidden="true" />{{
      t('common.loading')
    }}</span
  >
</template>

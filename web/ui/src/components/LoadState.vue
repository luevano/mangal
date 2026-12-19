<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ loading?: boolean; error?: string; empty?: boolean; emptyText?: string }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="error" class="alert alert-danger" data-test="load-error">{{ error }}</div>
  <div v-else-if="loading" class="text-secondary my-3">
    <span class="spinner-border spinner-border-sm me-2" />{{ t('common.loading') }}
  </div>
  <div v-else-if="empty" class="text-secondary my-3">
    {{ emptyText ?? t('common.nothing_here') }} <slot />
  </div>
</template>

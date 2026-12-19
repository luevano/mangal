<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { crumbs } from '@/stores/crumbs'
const { t } = useI18n()
crumbs(() => [{ title: t('not_found.title') }])
</script>

<template>
  <h4>{{ t('not_found.title') }}</h4>
  <p>
    {{ t('not_found.nothing') }}
    <RouterLink :to="{ name: 'library' }">{{ t('not_found.library') }}</RouterLink>
  </p>
</template>

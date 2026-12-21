<script setup lang="ts">
import GoToCard from '@/components/GoToCard.vue'
import { useI18n } from 'vue-i18n'
import { crumbs } from '@/stores/crumbs'
const { t } = useI18n()
crumbs(() => [{ title: t('not_found.title') }])
</script>

<template>
  <h4>{{ t('not_found.title') }}</h4>
  <p class="text-secondary">{{ t('not_found.nothing') }}</p>
  <GoToCard
    class="not-found-goto"
    icon="bi-collection"
    :title="t('not_found.library')"
    :to="{ name: 'library' }"
  />
</template>

<style scoped>
.not-found-goto {
  max-width: 24rem;
}
</style>

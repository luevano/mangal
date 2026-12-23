<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useStatus } from '@/stores/status'

// a library manga's health errors and warnings as a badge leading to them (the health page of
// that manga), nothing without any; the counts come with the server's status
const props = defineProps<{ manga: number }>()
const { t } = useI18n()
const st = useStatus()
const n = computed(() => st.healthOf.get(props.manga))
</script>

<template>
  <RouterLink
    v-if="n"
    :to="{ name: 'health', query: { manga } }"
    class="badge text-decoration-none"
    :class="n.errors ? 'text-bg-danger' : 'text-bg-warning'"
    :title="
      [
        n.errors ? t('health.page.errors', { n: n.errors }) : '',
        n.warnings ? t('health.page.warnings', { n: n.warnings }) : ''
      ]
        .filter(Boolean)
        .join(' · ')
    "
    data-test="health-badge"
    ><i class="bi" :class="n.errors ? 'bi-x-octagon' : 'bi-exclamation-triangle'" />
    {{ n.errors + n.warnings }}</RouterLink
  >
</template>

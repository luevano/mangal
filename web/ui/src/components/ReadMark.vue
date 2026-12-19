<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { date } from '@/composables/format'

// a chapter's read cell: ✓ (and how many times past one), when last in the tooltip
defineProps<{ reads?: number; last?: string }>()
const { t } = useI18n()
</script>

<template>
  <span
    v-if="reads"
    class="text-success text-nowrap"
    :title="
      last
        ? t('chapter.read_tip_last', { n: reads, date: date(last) })
        : t('chapter.read_tip', { n: reads })
    "
    ><i class="bi bi-check2" />{{ reads > 1 ? reads : '' }}</span
  >
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Reading } from '@/api/schemas'
import { date } from '@/composables/format'

// a chapter's read cell: ✓ (and how many times past one), when last in the tooltip; one left
// halfway says its page
defineProps<{ reads?: number; last?: string; reading?: Reading }>()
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
  <span
    v-if="reading"
    class="badge text-bg-light border text-nowrap"
    :class="{ 'ms-1': reads }"
    :title="
      reading.pages
        ? t('chapter.reading_of', { n: reading.page, pages: reading.pages })
        : t('chapter.reading', { n: reading.page })
    "
    data-test="reading"
    ><i class="bi bi-book me-1" />{{ reading.page
    }}{{ reading.pages ? `/${reading.pages}` : '' }}</span
  >
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'

// a chapter table's # cell: on a phone, without room for the volume's column, its volume too
defineProps<{ number: number; volume?: number }>()
const { t } = useI18n()
</script>

<template>
  {{ num(number)
  }}<small v-if="volume" class="d-block d-sm-none text-nowrap text-secondary"
    >{{ t('chapters.column.volume') }} {{ num(volume) }}</small
  >
</template>

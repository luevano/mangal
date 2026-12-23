<script setup lang="ts">
// PagerNav is prev/next over a list paged by size (the server's limit/offset or usePager).
import { useI18n } from 'vue-i18n'
import { vShortcut } from '@/composables/shortcuts'

const { t } = useI18n()
// nested: a list within the page's, without its keys
defineProps<{ total: number; size: number; nested?: boolean }>()
const offset = defineModel<number>({ required: true })
</script>

<template>
  <nav v-if="total > size" class="d-flex gap-2 align-items-center my-2" data-test="pager">
    <button
      v-shortcut="!nested && { keys: '[', what: t('shortcuts.prev') }"
      class="btn btn-sm btn-outline-secondary"
      :disabled="offset === 0"
      @click="offset = Math.max(0, offset - size)"
    >
      {{ t('pager.prev') }}
    </button>
    <span class="small">{{
      t('pager.range', { from: offset + 1, to: Math.min(offset + size, total), total })
    }}</span>
    <button
      v-shortcut="!nested && { keys: ']', what: t('shortcuts.next') }"
      class="btn btn-sm btn-outline-secondary"
      :disabled="offset + size >= total"
      data-test="pager-next"
      @click="offset += size"
    >
      {{ t('pager.next') }}
    </button>
  </nav>
</template>

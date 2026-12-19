<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'

// the next chapter to read: Start on the first one, Continue after
defineProps<{ chapter: number; title?: string; start: boolean }>()
defineEmits<{ click: [] }>()
const { t } = useI18n()
</script>

<template>
  <button
    class="btn btn-sm btn-primary"
    data-test="read-next"
    :title="t('reader.next.title')"
    @click="$emit('click')"
  >
    <i class="bi bi-book" />
    {{ t(start ? 'reader.next.start' : 'reader.next.continue', { n: num(chapter) })
    }}<span v-if="title" class="d-none d-lg-inline"> ({{ title }})</span>
  </button>
</template>

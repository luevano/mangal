<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'
import { vShortcut } from '@/composables/shortcuts'

// the next chapter to read: Start on the first one, Continue after
const props = defineProps<{ chapter: number; title?: string; start: boolean }>()
defineEmits<{ click: [] }>()
const { t } = useI18n()
const words = computed(() =>
  t(props.start ? 'reader.next.start' : 'reader.next.continue', { n: num(props.chapter) })
)
</script>

<template>
  <button
    v-shortcut="{ keys: 'r', what: words }"
    class="btn btn-sm btn-primary"
    data-test="read-next"
    :title="t('reader.next.title')"
    @click="$emit('click')"
  >
    <i class="bi bi-book" />
    {{ words }}<span v-if="title" class="d-none d-lg-inline"> ({{ title }})</span>
  </button>
</template>

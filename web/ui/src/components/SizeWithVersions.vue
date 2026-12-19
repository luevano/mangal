<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { size as fmt } from '@/composables/format'

// a size in use and, muted in parentheses, with the other versions (MANGA-102): a
// chapter's (others: how many it has) or a manga's total (no others)
const props = defineProps<{ size?: number; all?: number; others?: number }>()
const { t } = useI18n()
const extra = computed(() => !!props.size && !!props.all && props.all > props.size)
const tip = computed(() => {
  if (!extra.value) return undefined
  const args = { used: fmt(props.size), all: fmt(props.all), n: props.others ?? 0 }
  return props.others
    ? t('library.versions.size_tip', args, props.others)
    : t('library.versions.total_size_tip', args)
})
</script>

<template>
  <span v-if="size" :title="tip" data-test="size-with-versions"
    >{{ fmt(size)
    }}<span v-if="extra" class="text-secondary" data-test="size-all"> ({{ fmt(all) }})</span></span
  >
</template>

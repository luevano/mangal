<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingBadge from '@/components/LoadingBadge.vue'
import { localeTime } from '@/composables/format'
import type { useProviderChapters } from '@/composables/providerChapters'

// a provider's chapter list, in its page's row of buttons, right of the processing badge (the
// library manga's and the provider manga's): "Loading…" at first, then when the site listed
// it and Refresh, spinning while it's asked again
const props = defineProps<{ found: ReturnType<typeof useProviderChapters> }>()
const { t } = useI18n()
// when its cache drops it, and which cache that is
const tip = computed(() => {
  const { cache: from, expires, left } = props.found
  const cache = t(
    from.value === 'provider' ? 'library.chapters.cache_provider' : 'library.chapters.cache_shared'
  )
  return expires.value
    ? t('library.chapters.listed_tip', {
        until: localeTime(new Date(expires.value), { hour: '2-digit', minute: '2-digit' }),
        left: left.value,
        cache
      })
    : t('library.chapters.listed_tip_kept', { cache })
})
</script>

<template>
  <LoadingBadge v-if="found.loading.value && !found.data.value" data-test="finding" />
  <template v-else>
    <span
      v-if="found.data.value"
      class="small text-secondary align-self-center"
      data-test="found-age"
      :title="tip"
      >{{ t('library.chapters.listed', { age: found.age.value }) }}</span
    >
    <button
      type="button"
      class="badge text-bg-light border align-self-center"
      :disabled="found.loading.value"
      data-test="refresh-found"
      @click="found.get(true).catch(() => {})"
    >
      <span
        v-if="found.loading.value"
        class="spinner-border spinner-border-sm"
        aria-hidden="true"
      /><i v-else class="bi bi-arrow-clockwise" />{{ t('library.chapters.refresh') }}
    </button>
  </template>
</template>

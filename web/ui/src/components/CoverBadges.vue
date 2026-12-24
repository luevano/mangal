<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { LibraryCover } from '@/api/schemas'
import { languageName, num } from '@/composables/format'

const { t } = useI18n()

// a library manga's cover's volume, language, type and use: what it is, nothing to click
defineProps<{ cover: LibraryCover; main?: boolean }>()
</script>

<template>
  <span class="d-inline-flex flex-wrap gap-1">
    <span v-if="cover.volume" class="badge text-bg-light border" data-test="cover-volume">{{
      t('volumes.volume', { n: num(cover.volume) })
    }}</span>
    <span
      v-if="cover.locale"
      class="badge text-bg-light border"
      :title="languageName(cover.locale)"
      data-test="cover-language"
      >{{ cover.locale }}</span
    >
    <span
      v-if="cover.kind"
      class="badge text-bg-light border text-truncate mw-100"
      :title="t('covers.type')"
      data-test="cover-type"
      >{{ cover.kind }}</span
    >
    <span
      v-if="main"
      class="badge text-bg-success"
      :title="t('covers.main_tip')"
      data-test="main-cover"
      >{{ t('covers.main') }}</span
    >
    <span v-if="cover.active" class="badge text-bg-primary" data-test="active-cover">{{
      t('covers.in_use')
    }}</span>
  </span>
</template>

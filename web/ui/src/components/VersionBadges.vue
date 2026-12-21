<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ChapterVersion } from '@/api/schemas'
import { kindWords, versionLabel } from '@/composables/versions'
import { useProviders } from '@/stores/providers'

// a chapter version's badges, one rule wherever a version shows (the chapter's row, its
// version rows, the info dialog): its kind, and "in use" on the active one. A badge never
// repeats a column: no "other provider", the Provider column names it. Never clickable: the
// row's buttons act on it (info, compare); what it is in the tooltip. alone: the chapter's
// only version, "in use" says nothing.
defineProps<{ version: ChapterVersion; alone?: boolean }>()
const providerName = useProviders().name
const { t } = useI18n()
</script>

<template>
  <span class="text-nowrap" :title="versionLabel(version, providerName)" data-test="version-badges">
    <span
      v-if="version.kind !== 'provider'"
      class="badge rounded-pill text-bg-light border fw-normal me-1"
      data-test="version-kind"
      ><i v-if="version.kind === 'repack'" class="bi bi-gear" />{{
        kindWords[version.kind] ?? version.kind
      }}</span
    >
    <span
      v-if="version.active && !alone"
      class="badge rounded-pill text-bg-success fw-normal"
      data-test="version-in-use"
      >{{ t('versions.in_use') }}</span
    >
  </span>
</template>

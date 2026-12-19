<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChapterVersion } from '@/api/schemas'
import { originOf, titleRest } from '@/composables/versions'

// what a version is, as a chapter row says its title: the origin manga's title as its
// provider names it ("Chainsaw Man (Official Colored)"), the chapter's title there when it
// isn't the library's; a repack its source's, its steps after it (muted). The full title
// always: what goes past the library manga's title is bold, only when it literally starts
// with it.
const props = defineProps<{
  version: ChapterVersion
  versions: ChapterVersion[]
  mangaTitle?: string
  chapterTitle?: string
}>()
const { t } = useI18n()
const origin = computed(() => originOf(props.version, props.versions))
const title = computed(() => titleRest(origin.value.manga_title ?? '', props.mangaTitle))
const chapter = computed(() =>
  origin.value.chapter_title && origin.value.chapter_title !== props.chapterTitle
    ? origin.value.chapter_title
    : ''
)
</script>

<template>
  <span data-test="version-title">
    <template v-if="origin.manga_title"
      >{{ title[0] }}<strong v-if="title[1]">{{ title[1] }}</strong></template
    >
    <span v-else class="text-secondary">{{ t('versions.title_not_recorded') }}</span>
    <template v-if="chapter"> · {{ chapter }}</template>
    <span
      v-if="version.kind === 'repack' && version.steps?.length"
      class="text-secondary"
      data-test="version-steps"
    >
      · {{ version.steps.join(', ') }}</span
    >
  </span>
</template>

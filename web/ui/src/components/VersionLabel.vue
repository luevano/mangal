<script setup lang="ts">
import { computed } from 'vue'
import type { ChapterVersion } from '@/api/schemas'
import ProviderName from '@/components/ProviderName.vue'
import VersionTitle from '@/components/VersionTitle.vue'
import { num, size } from '@/composables/format'
import { originOf } from '@/composables/versions'

// a version in one line where it isn't a row (the compare's sides, the info's other
// versions): its origin provider as a badge with its icon, its title, format · size · pages
const props = defineProps<{ version: ChapterVersion; versions: ChapterVersion[]; mangaTitle?: string; chapterTitle?: string }>()
const provider = computed(() => originOf(props.version, props.versions).provider)
</script>

<template>
  <span data-test="version-label"
    ><span v-if="provider" class="badge text-bg-light border fw-normal me-1" data-test="version-label-provider"><ProviderName :id="provider" icon /></span
    ><VersionTitle :version="version" :versions="versions" :manga-title="mangaTitle" :chapter-title="chapterTitle" /><span class="text-secondary fw-normal">
      · {{ version.format }}<template v-if="version.size"> · {{ size(version.size) }}</template><template v-if="version.pages"> · {{ num(version.pages) }} {{ version.pages === 1 ? 'page' : 'pages' }}</template></span
    ></span
  >
</template>

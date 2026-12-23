<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import CopyButton from '@/components/CopyButton.vue'

// a badge with one thing to do, open its page (a badge with more is a menu: DropMenu): its
// words and value are text to select, the value has a copy button, only the ↗ opens the page
// (url a site's, to one of mangal's), in a new tab. The slot is the icon and the name; a long
// value is cut, whole in the tooltip and when copied; extra goes after the value
defineProps<{
  value: string
  copyLabel: string
  openLabel: string
  title?: string
  url?: string
  to?: RouteLocationRaw
}>()
</script>

<template>
  <span class="badge text-bg-secondary link-badge" :title="title"
    ><slot /><span class="link-value user-select-all" data-test="link-badge-value">{{ value }}</span
    ><slot name="extra" /><CopyButton :text="value" :label="copyLabel" /><a
      v-if="url"
      :href="url"
      target="_blank"
      rel="noopener noreferrer"
      :title="openLabel"
      :aria-label="openLabel"
      data-test="link-badge-open"
      ><i class="bi bi-box-arrow-up-right" /></a
    ><RouterLink
      v-else-if="to"
      :to="to"
      target="_blank"
      :title="openLabel"
      :aria-label="openLabel"
      data-test="link-badge-open"
      ><i class="bi bi-box-arrow-up-right" /></RouterLink
  ></span>
</template>

<style scoped>
.link-badge {
  user-select: text;
  cursor: auto;
}
.link-value {
  max-width: 10em;
  overflow: hidden;
  text-overflow: ellipsis;
}
.link-badge a,
.link-badge :deep(.btn) {
  color: inherit;
  font-size: inherit;
  opacity: 0.75;
}
.link-badge a:hover,
.link-badge a:focus-visible,
.link-badge :deep(.btn:hover),
.link-badge :deep(.btn:focus-visible) {
  opacity: 1;
}
</style>

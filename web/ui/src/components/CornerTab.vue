<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'

// a page without a tab of its own, by the status (Config): its icon, a click opens the page,
// where it widens (to the left) into that page's open tab, its name growing in; the bell is
// the same with its popup first
const props = defineProps<{ name: string; title: string; icon: string }>()
const route = useRoute()
const here = computed(() => route.name === props.name || route.path.startsWith(`/${props.name}/`))
</script>

<template>
  <span class="corner-slot d-inline-flex">
    <RouterLink
      :to="{ name }"
      :class="
        here ? 'btn btn-sm corner-tab here' : 'btn btn-sm btn-outline-secondary py-0 corner-tab'
      "
      :title="title"
      :data-test="`corner-${name}`"
    >
      <i class="bi" :class="icon" /><span class="corner-label" :class="{ shown: here }">{{
        title
      }}</span>
    </RouterLink>
  </span>
</template>

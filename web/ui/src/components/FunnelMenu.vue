<script setup lang="ts">
import DropMenu from '@/components/DropMenu.vue'

// the funnel at the left of a filter or search box (FilterBox, SearchBar): its menu holds the
// box's options as sections (a dropdown-header, then a TickList); count: how many are set (or
// "2/5"), shown filled beside the funnel; on: the funnel glows in the accent (filtering)
defineProps<{ count?: number | string; on?: boolean; title: string; toggleTest: string }>()
</script>

<template>
  <DropMenu
    :caret="false"
    :toggle-class="`btn btn-outline-secondary${on ? ' filter-on' : ''}`"
    :title="title"
    menu-class="filter-menu p-2"
    :toggle-test="toggleTest"
  >
    <template #toggle
      ><i class="bi" :class="count ? 'bi-funnel-fill' : 'bi-funnel'" /><span
        v-if="count"
        class="ms-1"
        >{{ count }}</span
      ></template
    >
    <slot />
  </DropMenu>
</template>

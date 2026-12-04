<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useCrumbs } from '@/stores/crumbs'
const c = useCrumbs()
// the last crumb is the page itself: shown as where you are, when there's a trail to it
const parents = computed(() => c.list.slice(0, -1))
const current = computed(() => c.list[c.list.length - 1])
</script>

<template>
  <h1 v-if="c.list.length" class="visually-hidden">{{ c.list[c.list.length - 1]!.title }}</h1>
  <nav v-if="parents.length" aria-label="breadcrumb">
    <ol class="breadcrumb small mb-3" data-test="crumbs">
      <li v-for="(cr, i) in parents" :key="i" class="breadcrumb-item">
        <RouterLink v-if="cr.to" :to="cr.to">{{ cr.title }}</RouterLink>
        <span v-else>{{ cr.title }}</span>
      </li>
      <li class="breadcrumb-item active text-truncate" aria-current="page">{{ current!.title }}</li>
    </ol>
  </nav>
</template>

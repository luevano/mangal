<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from 'vue-router'

// a link to where a setting or a login is fixed (Config, Accounts): a small grey button
// with the icon (a gear by default) before the text
withDefaults(defineProps<{ to: RouteLocationRaw; icon?: string }>(), { icon: 'bi-gear' })
</script>

<template>
  <RouterLink class="btn btn-setting" :to="to"><i class="bi me-1" :class="icon" /><slot /></RouterLink>
</template>

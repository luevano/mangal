<script setup lang="ts">
// a disk path or file name: always this look (Bootstrap's magenta code), everywhere in the
// web UI; never muted, a path is primary content. gone: one that goes away (struck through).
defineProps<{ path: string; gone?: boolean }>()
</script>

<template>
  <code
    class="file-chip text-break"
    :class="{ 'text-decoration-line-through opacity-75': gone }"
    data-test="file-chip"
    ><slot>{{ path }}</slot></code
  >
</template>

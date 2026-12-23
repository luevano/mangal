<script setup lang="ts">
// what a choice, a switch or a › shows and hides in place: it slides open and closed
// (instead of a bare v-if). Once open nothing clips it: a menu in it can hang out
defineProps<{ open: boolean }>()
</script>

<template>
  <Transition name="unfold">
    <div v-if="open" class="unfold unfold-free">
      <div class="unfold-clip"><slot /></div>
    </div>
  </Transition>
</template>

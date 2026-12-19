<script setup lang="ts">
// the list of a plan's or a result's rows (PlanRow), scrolling past a screenful
</script>

<template>
  <ul class="list-group small plan-rows mb-2" data-test="plan-rows">
    <slot />
  </ul>
</template>

<style scoped>
.plan-rows {
  max-height: 55vh;
  overflow-y: auto;
}
</style>

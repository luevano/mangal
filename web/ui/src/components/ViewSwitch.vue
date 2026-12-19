<script setup lang="ts">
// a page's views (All, Paused, …): one segmented button group, the chosen one filled
const model = defineModel<string>({ required: true })
defineProps<{ options: { value: string; label: string }[] }>()
</script>

<template>
  <div class="btn-group btn-group-sm flex-wrap" role="group">
    <button
      v-for="o in options"
      :key="o.value"
      type="button"
      class="btn"
      :class="model === o.value ? 'btn-secondary' : 'btn-outline-secondary'"
      :aria-pressed="model === o.value"
      @click="model = o.value"
    >
      {{ o.label }}
    </button>
  </div>
</template>

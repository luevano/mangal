<script setup lang="ts">
import { ref } from 'vue'

// a small clipboard button for a value (an id, a path): a check a moment after it copied
const props = defineProps<{ text: string; label: string }>()
const copied = ref(false)
async function copy() {
  try {
    await navigator.clipboard.writeText(props.text)
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    // not over plain HTTP off localhost: the value is selectable by hand
  }
}
</script>

<template>
  <button
    type="button"
    class="btn btn-link btn-sm p-0 lh-1"
    :title="label"
    :aria-label="label"
    data-test="copy"
    @click.stop="copy"
  >
    <i class="bi" :class="copied ? 'bi-clipboard-check' : 'bi-clipboard'" />
  </button>
</template>

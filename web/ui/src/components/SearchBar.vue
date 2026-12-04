<script setup lang="ts">
// a search box with its button, what the page adds after it (the slot: a filter, by id);
// not a form, so it can sit in a dialog's
const q = defineModel<string>({ required: true })
defineProps<{ disabled?: boolean; placeholder?: string }>()
const emit = defineEmits<{ submit: [q: string] }>()
function submit() {
  if (q.value.trim()) emit('submit', q.value.trim())
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center mb-3">
    <div class="input-group search-bar">
      <input v-model="q" class="form-control" :placeholder="placeholder ?? 'search'" data-test="search-input" @keydown.enter.prevent="submit" />
      <button class="btn btn-primary" type="button" :disabled="disabled || !q.trim()" data-test="search-submit" @click="submit"><i class="bi bi-search me-1" />Search</button>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.search-bar {
  max-width: 32rem;
}
</style>

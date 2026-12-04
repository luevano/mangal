<script setup lang="ts">
// a search box with its button, what the page adds after it (the slot: a filter, by id);
// not a form, so it can sit in a dialog's
const q = defineModel<string>({ default: '' })
// small: a card's (small, no margin under it); narrow: room after it for the filter
defineProps<{ disabled?: boolean; placeholder?: string; small?: boolean; narrow?: boolean }>()
const emit = defineEmits<{ submit: [q: string] }>()
function submit() {
  if (q.value.trim()) emit('submit', q.value.trim())
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center" :class="{ 'mb-3': !small }">
    <div class="input-group" :class="{ 'input-group-sm': small, 'search-bar': narrow, 'flex-grow-1 w-auto': !narrow }">
      <input v-model="q" class="form-control" :placeholder="placeholder ?? 'search'" data-test="search-input" @keydown.enter.prevent="submit" />
      <button class="btn btn-primary" type="button" :disabled="disabled || !q.trim()" data-test="search-submit" @click="submit"><i class="bi bi-search" /><template v-if="!small"> Search</template></button>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.search-bar {
  max-width: 32rem;
}
</style>

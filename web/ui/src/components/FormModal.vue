<script setup lang="ts">
import ModalShell from '@/components/ModalShell.vue'

// a dialog with a form: Cancel and the submit button (danger: red, a removal)
defineProps<{ title: string; open: boolean; submitText?: string; disabled?: boolean; size?: 'sm' | 'lg' | 'xl'; danger?: boolean }>()
const emit = defineEmits<{ close: []; submit: [] }>()
</script>

<template>
  <ModalShell :title="title" :open="open" :size="size" form @close="emit('close')" @submit="emit('submit')">
    <slot />
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn" :class="danger ? 'btn-danger' : 'btn-primary'" :disabled="disabled" data-test="form-submit">{{ submitText ?? 'OK' }}</button>
    </template>
  </ModalShell>
</template>

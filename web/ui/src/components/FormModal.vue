<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import ModalShell, { type ModalSize } from '@/components/ModalShell.vue'

// a dialog with a form: Cancel and the submit button (danger: red, a removal); a click
// outside never closes it (an edit isn't lost by a stray click), busy (saving) can't be closed
defineProps<{
  title: string
  open: boolean
  submitText?: string
  disabled?: boolean
  size?: ModalSize
  tall?: boolean
  danger?: boolean
  busy?: boolean
}>()
const emit = defineEmits<{ close: []; submit: [] }>()
const { t } = useI18n()
</script>

<template>
  <ModalShell
    :title="title"
    :open="open"
    :size="size"
    :tall="tall"
    :busy="busy"
    form
    @close="emit('close')"
    @submit="emit('submit')"
  >
    <slot />
    <template #footer="{ cancel }">
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">
        {{ cancel }}
      </button>
      <button
        type="submit"
        class="btn"
        :class="danger ? 'btn-danger' : 'btn-primary'"
        :disabled="disabled || busy"
        data-test="form-submit"
      >
        {{ submitText ?? t('common.ok') }}
      </button>
    </template>
  </ModalShell>
</template>

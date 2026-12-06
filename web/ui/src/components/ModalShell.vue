<script setup lang="ts">
// every dialog's frame: title and ×, the body (default slot), the buttons (footer slot);
// escape closes it; form makes the content a form (enter submits)
defineOptions({ inheritAttrs: false })
defineProps<{ title: string; open: boolean; size?: 'sm' | 'lg' | 'xl'; dialogClass?: string; form?: boolean }>()
const emit = defineEmits<{ close: []; submit: [] }>()
</script>

<template>
  <template v-if="open">
    <div class="modal d-block" tabindex="-1" role="dialog" aria-modal="true" v-bind="$attrs" @keydown.esc="emit('close')">
      <div class="modal-dialog modal-dialog-scrollable" :class="[size ? `modal-${size}` : '', dialogClass]">
        <component :is="form ? 'form' : 'div'" class="modal-content" @submit.prevent="emit('submit')">
          <div class="modal-header">
            <h5 class="modal-title">{{ title }}</h5>
            <button type="button" class="btn-close" aria-label="Close" @click="emit('close')" />
          </div>
          <div class="modal-body"><slot /></div>
          <div v-if="$slots.footer" class="modal-footer"><slot name="footer" /></div>
        </component>
      </div>
    </div>
    <div class="modal-backdrop show" />
  </template>
</template>

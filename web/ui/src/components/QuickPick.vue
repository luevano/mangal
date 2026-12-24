<script setup lang="ts">
import { useId } from 'vue'
import PickBox from '@/components/PickBox.vue'

// a value picked with a click from the usual ones, or typed: undefined is a choice too
// (leave it as it is) when an option has it
export interface QuickOption {
  value: string | undefined
  label: string
  tip?: string
}
defineProps<{
  label: string
  options: QuickOption[]
  // the text box: what to type in it, a number's
  other: string
  number?: boolean
  test: string
}>()
const model = defineModel<string>()
const group = useId()
</script>

<template>
  <fieldset class="mb-3">
    <legend class="small fw-semibold mb-1">{{ label }}</legend>
    <div class="d-flex flex-wrap align-items-center gap-1 small">
      <PickBox
        v-for="o in options"
        :key="o.value ?? 'keep'"
        :group="group"
        :checked="model === o.value"
        :tip="o.tip"
        :data-test="`${test}-${o.value === undefined ? 'keep' : o.value || 'none'}`"
        @pick="model = o.value"
        >{{ o.label }}</PickBox
      >
      <input
        :value="options.some((o) => o.value === model) ? '' : model"
        :type="number ? 'number' : 'text'"
        :min="number ? 0 : undefined"
        :step="number ? 'any' : undefined"
        autocomplete="off"
        class="form-control form-control-sm other"
        :placeholder="other"
        :aria-label="`${label}: ${other}`"
        :data-test="test"
        @input="model = ($event.target as HTMLInputElement).value.trim()"
      />
    </div>
  </fieldset>
</template>

<style scoped>
.other {
  width: 11rem;
}
</style>

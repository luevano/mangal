<script setup lang="ts">
import { useId } from 'vue'

// one of several to pick (a name, a side, an option): an outlined box, the picked one tinted
// with a check (its room kept, nothing moves); group: the choice it's one of. block: as wide
// as its place, for a choice with a line under it. Attributes go to the radio.
defineOptions({ inheritAttrs: false })
defineProps<{
  group: string
  checked: boolean
  disabled?: boolean
  block?: boolean
  tip?: string
}>()
const emit = defineEmits<{ pick: [] }>()
const auto = useId()
</script>

<template>
  <input
    :id="($attrs.id as string) ?? auto"
    class="btn-check"
    type="radio"
    :name="group"
    :checked="checked"
    :disabled="disabled"
    v-bind="$attrs"
    @change="emit('pick')"
  />
  <label
    class="pick-box"
    :class="{ 'pick-block': block }"
    :for="($attrs.id as string) ?? auto"
    :title="tip"
    ><i class="bi bi-check-lg" /><span class="min-w-0 flex-grow-1"><slot /></span
  ></label>
</template>

<style scoped>
.pick-box {
  display: inline-flex;
  gap: 0.25rem;
  cursor: pointer;
  padding: 0.125rem 0.5rem 0.125rem 0.25rem;
  border: 1px solid var(--bs-border-color);
  border-radius: var(--bs-border-radius);
  color: var(--bs-secondary-color);
  font-weight: normal;
  transition:
    color 0.15s,
    background-color 0.15s,
    border-color 0.15s;
}
.pick-block {
  display: flex;
  padding: 0.375rem 0.75rem 0.375rem 0.5rem;
}
.pick-box .bi-check-lg {
  visibility: hidden;
}
.pick-box:hover {
  border-color: var(--mg-picked-edge);
}
.btn-check:checked + .pick-box {
  border-color: var(--mg-picked-edge);
  background-color: var(--mg-picked-bg);
  color: var(--bs-emphasis-color);
}
.btn-check:checked + .pick-box > .bi-check-lg {
  visibility: visible;
  color: var(--mg-picked-edge);
}
.btn-check:focus-visible + .pick-box {
  outline: 2px solid var(--mg-picked-edge);
  outline-offset: 1px;
}
.btn-check:disabled + .pick-box {
  cursor: default;
}
.btn-check:disabled:not(:checked) + .pick-block {
  opacity: 0.5;
}
</style>

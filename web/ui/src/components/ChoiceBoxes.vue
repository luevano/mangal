<script setup lang="ts" generic="T extends string | boolean">
import { useId } from 'vue'
import PickBox from '@/components/PickBox.vue'

// what a dialog does, picked from a few: a box each (PickBox) with its name and a line saying
// what it means; badge: a word after the name (suggested); test: each radio's data-test and id
// (test-<value>). columns: side by side while they fit. The default slot replaces the name.
export interface Choice<V> {
  value: V
  label: string
  help?: string
  icon?: string
  badge?: string
  disabled?: boolean
}
defineProps<{ choices: Choice<T>[]; test: string; columns?: boolean; disabled?: boolean }>()
const model = defineModel<T>()
const group = useId()
</script>

<template>
  <div class="choice-boxes" :class="{ 'choice-columns': columns }" role="radiogroup">
    <div v-for="c in choices" :key="String(c.value)">
      <PickBox
        :id="`${test}-${c.value}`"
        block
        :group="group"
        :checked="model === c.value"
        :disabled="disabled || c.disabled"
        :data-test="`${test}-${c.value}`"
        @pick="model = c.value"
      >
        <span :class="{ 'choice-name': c.help }"
          ><slot :choice="c"
            ><i v-if="c.icon" class="bi me-1" :class="c.icon" />{{ c.label
            }}<span v-if="c.badge" class="badge text-bg-info ms-2">{{ c.badge }}</span></slot
          ></span
        >
        <span v-if="c.help" class="d-block small text-secondary">{{ c.help }}</span>
      </PickBox>
    </div>
  </div>
</template>

<style scoped>
.choice-boxes {
  display: grid;
  gap: 0.375rem;
}
.choice-name {
  font-weight: 600;
  color: var(--bs-emphasis-color);
}
.choice-columns {
  grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
}
.choice-columns :deep(.pick-block) {
  height: 100%;
}
</style>

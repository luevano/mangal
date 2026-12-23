<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
// a filter's values to tick, the same everywhere (a column's funnel, the providers a search
// asks, a page's filter box): All / None, then a tick per value (its count when known);
// off: the values unticked
import SiteIcon from '@/components/SiteIcon.vue'
import { between } from '@/composables/useSelection'
const { t } = useI18n()
const id = useId()

// provider, source: the value's provider or metadata site, its icon before the label
const props = withDefaults(
  defineProps<{
    options: { value: string; label: string; count?: number; provider?: string; source?: string }[]
    off: string[]
    allNone?: boolean
  }>(),
  { allNone: true }
)
const emit = defineEmits<{ set: [off: string[]] }>()
// shift: every value since the last one clicked
let last: string | undefined
let shift = false
function tick(v: string, on: boolean) {
  const off = new Set(props.off)
  const list = shift && last ? between(props.options, (o) => o.value, last, v) : []
  for (const x of list.length ? list.map((o) => o.value) : [v]) {
    if (on) off.delete(x)
    else off.add(x)
  }
  last = v
  shift = false
  emit('set', [...off])
}
</script>

<template>
  <div>
    <div v-if="allNone" class="d-flex gap-2 mb-1">
      <button
        type="button"
        class="btn btn-sm btn-outline-secondary py-0"
        data-test="filter-all"
        @click="emit('set', [])"
      >
        {{ t('app.all') }}
      </button>
      <button
        type="button"
        class="btn btn-sm btn-outline-secondary py-0"
        data-test="filter-none"
        @click="
          emit(
            'set',
            options.map((o) => o.value)
          )
        "
      >
        {{ t('app.none') }}
      </button>
    </div>
    <label
      v-for="(o, i) in options"
      :key="o.value"
      class="form-check d-flex gap-2 mb-0 small"
      :class="{ 'opacity-50': o.count === 0 }"
    >
      <input
        class="form-check-input"
        type="checkbox"
        :checked="!off.includes(o.value)"
        :data-test="`filter-value-${o.value}`"
        :aria-label="o.label"
        :aria-describedby="o.count === undefined ? undefined : `${id}-${i}`"
        @click="shift = $event.shiftKey"
        @change="tick(o.value, ($event.target as HTMLInputElement).checked)"
      />
      <span class="form-check-label me-auto"
        ><SiteIcon
          v-if="o.provider || o.source"
          :provider="o.provider"
          :source="o.source"
          class="me-1"
        />{{ o.label }}</span
      >
      <span v-if="o.count !== undefined" :id="`${id}-${i}`" class="count text-secondary">{{
        o.count
      }}</span>
    </label>
  </div>
</template>

<style scoped>
.count {
  font-variant-numeric: tabular-nums;
}
</style>

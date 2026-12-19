<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Ref } from 'vue'
const { t } = useI18n()

// a table's select-all box (useSelection): ticked when every row is, half when some are
const props = defineProps<{
  sel: { allSelected: Ref<boolean>; some: Ref<boolean>; toggleAll: () => void }
}>()

function change(e: Event) {
  props.sel.toggleAll()
  // the browser ticks the box itself; when "all" stays false (a selection cleared) nothing
  // re-renders it, so set it back
  ;(e.target as HTMLInputElement).checked = props.sel.allSelected.value
}
</script>

<template>
  <input
    class="form-check-input"
    type="checkbox"
    :title="t('app.select_all')"
    data-test="select-all"
    :checked="sel.allSelected.value"
    :indeterminate="sel.some.value"
    @change="change"
  />
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DropMenu from '@/components/DropMenu.vue'
import type { Columns } from '@/composables/useColumns'

// a table's columns button (its header's right end): show or hide each, drag to reorder,
// reset; widths are dragged on the headers' edges
defineProps<{ cols: Columns }>()
const dragging = ref<string>()
const { t } = useI18n()
</script>

<template>
  <DropMenu
    class="columns-menu"
    toggle-class="btn btn-link btn-sm p-0 text-accent"
    :caret="false"
    align="end"
    menu-class="p-2 fw-normal"
    :title="t('library.columns.title')"
    :toggle-label="t('library.columns.label')"
    toggle-test="columns"
  >
    <template #toggle><i class="bi bi-layout-three-columns" /></template>
    <h6 class="dropdown-header px-1">{{ t('library.columns.header') }}</h6>
    <div
      v-for="c in cols.all.value"
      :key="c.id"
      class="d-flex align-items-center gap-2 px-1 rounded"
      :class="{ 'bg-body-secondary': dragging === c.id }"
      :draggable="!c.fixed"
      :data-test="`column-${c.id}`"
      @dragstart="dragging = c.id"
      @dragend="dragging = undefined"
      @dragover.prevent
      @drop.prevent="dragging && dragging !== c.id && !c.fixed && cols.move(dragging, c.id)"
    >
      <i class="bi bi-grip-vertical text-secondary" :class="c.fixed ? 'invisible' : 'drag'" />
      <input
        :id="`col-${c.id}`"
        class="form-check-input mt-0"
        type="checkbox"
        :checked="!cols.hidden(c.id)"
        :disabled="c.fixed"
        @change="cols.setShown(c.id, ($event.target as HTMLInputElement).checked)"
      />
      <label class="form-check-label text-nowrap flex-grow-1" :for="`col-${c.id}`">{{
        c.label
      }}</label>
    </div>
    <div class="dropdown-divider" />
    <button
      type="button"
      class="btn btn-sm btn-outline-secondary py-0"
      :disabled="!cols.changed.value"
      @click="cols.reset()"
    >
      {{ t('library.columns.reset') }}
    </button>
  </DropMenu>
</template>

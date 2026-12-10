<script setup lang="ts">
import { useSlots } from 'vue'
import DropMenu from '@/components/DropMenu.vue'

// a page's filter, the same everywhere: a funnel joined to the text box (its placeholder says
// what it looks in, fields); the page's other filters (the slot) open from the funnel, which
// counts the ones set (active) and clears them
const text = defineModel<string>({ default: '' })
defineProps<{ fields: string; active?: number }>()
const emit = defineEmits<{ clear: [] }>()
const slots = useSlots()
</script>

<template>
  <div class="filter-box input-group input-group-sm" role="search" data-test="filter-box">
    <DropMenu v-if="slots.default" :caret="false" title="Filters" menu-class="filter-box-menu p-3" toggle-test="filter-menu">
      <template #toggle><i class="bi bi-funnel" /><span v-if="active" class="badge text-bg-primary ms-1">{{ active }}</span></template>
      <h6 class="dropdown-header px-0 pt-0">Filters</h6>
      <div class="d-flex flex-column gap-2">
        <slot />
      </div>
      <button v-if="active" type="button" class="dropdown-item mt-2 px-0 small" data-test="filter-clear" @click="emit('clear')"><i class="bi bi-x-lg me-1" />Clear the filters</button>
    </DropMenu>
    <span v-else class="input-group-text" title="Filter"><i class="bi bi-funnel" /></span>
    <input v-model="text" type="search" class="form-control" :placeholder="`(${fields})`" :aria-label="`Filter by ${fields}`" data-test="filter-text" />
  </div>
</template>

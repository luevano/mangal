<script setup lang="ts">
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames } from '@/composables/format'

// Bind: a metadata site the manga has no id on yet (a bound one is replaced from its badge),
// or a search of every site
const props = defineProps<{ bound: string[] }>()
defineEmits<{ pick: [source?: string] }>()
const unbound = computed(() => Object.keys(sourceNames).filter((s) => !props.bound.includes(s)))
</script>

<template>
  <DropMenu align="end" toggle-class="btn btn-sm btn-outline-secondary" title="Give the manga a metadata id (shared by everyone)" data-test="bind">
    <template #toggle><i class="bi bi-link-45deg" /> Bind</template>
    <button v-for="s in unbound" :key="s" class="opens dropdown-item" :data-test="`bind-${s}`" @click="$emit('pick', s)"><SiteIcon :source="s" class="me-2" />{{ sourceNames[s] }}</button>
    <div v-if="unbound.length" class="dropdown-divider" />
    <button class="opens dropdown-item" data-test="bind-any" @click="$emit('pick')"><i class="bi bi-search me-2" />Search every site</button>
  </DropMenu>
</template>

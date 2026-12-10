<script setup lang="ts">
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useMetadataSources } from '@/composables/metadataSources'

// Bind: a metadata site the server searches (one with an id already is replaced), or all of them
defineEmits<{ pick: [source?: string] }>()
const sources = useMetadataSources()
</script>

<template>
  <DropMenu align="end" toggle-class="btn btn-sm btn-outline-secondary" title="Give the manga a metadata id (the same for every user)" data-test="bind">
    <template #toggle><i class="bi bi-link-45deg" /> Bind</template>
    <button v-for="s in sources" :key="s.code" class="opens dropdown-item" :data-test="`bind-${s.code}`" @click="$emit('pick', s.code)"><SiteIcon :source="s.code" class="me-2" />{{ s.name }}</button>
    <div v-if="sources.length" class="dropdown-divider" />
    <button class="opens dropdown-item" data-test="bind-any" @click="$emit('pick')"><i class="bi bi-search me-2" />Search all</button>
  </DropMenu>
</template>

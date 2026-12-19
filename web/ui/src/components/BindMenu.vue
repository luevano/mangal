<script setup lang="ts">
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useI18n } from 'vue-i18n'
import { useMetadataSources } from '@/composables/metadataSources'

// Bind: a metadata site the server searches (one with an id already is replaced), or all of them
defineEmits<{ pick: [source?: string] }>()
const sources = useMetadataSources()
const { t } = useI18n()
</script>

<template>
  <DropMenu
    align="end"
    toggle-class="btn btn-sm btn-outline-secondary"
    :title="t('metadata.bind.title')"
    data-test="bind"
  >
    <template #toggle><i class="bi bi-link-45deg" /> {{ t('plan.verb.bind') }}</template>
    <button
      v-for="s in sources"
      :key="s.code"
      class="opens dropdown-item"
      :data-test="`bind-${s.code}`"
      @click="$emit('pick', s.code)"
    >
      <SiteIcon :source="s.code" class="me-2" />{{ s.name }}
    </button>
    <div v-if="sources.length" class="dropdown-divider" />
    <button class="opens dropdown-item" data-test="bind-any" @click="$emit('pick')">
      <i class="bi bi-search me-2" />{{ t('metadata.bind.search_all') }}
    </button>
  </DropMenu>
</template>

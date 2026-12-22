<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import MenuHead from '@/components/MenuHead.vue'
import SourceBadge from '@/components/SourceBadge.vue'

// a provider's manga in a plan: its provider's badge, whose menu has the title, the id to
// copy and its page (another tab, the plan stays open)
defineProps<{ provider: string; id?: string; title?: string }>()
const { t } = useI18n()
</script>

<template>
  <SourceBadge v-if="id" :source="{ provider, manga_id: id, title: title ?? '', current: false }"
    ><MenuHead :label="title" :value="id" :copy-label="t('library.source.copy_id')" /><RouterLink
      class="dropdown-item"
      target="_blank"
      :to="{ name: 'provider-manga', params: { provider, manga: id } }"
      ><i class="bi bi-broadcast me-2" />{{ t('library.source.provider_page') }}</RouterLink
    ></SourceBadge
  >
  <SourceBadge v-else :source="{ provider, manga_id: '', title: title ?? '', current: false }" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LinkBadge from '@/components/LinkBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import SourceBadge from '@/components/SourceBadge.vue'

// a provider's manga in a plan: its provider and id, to copy, and its page (another tab, the
// plan stays open); without an id only the provider
const props = defineProps<{ provider: string; id?: string; title?: string }>()
const { t } = useI18n()
const tip = computed(() => [props.title, props.id].filter(Boolean).join(' · '))
</script>

<template>
  <LinkBadge
    v-if="id"
    :value="id"
    :title="tip"
    :to="{ name: 'provider-manga', params: { provider, manga: id } }"
    :copy-label="t('library.source.copy_id')"
    :open-label="t('library.source.provider_page')"
    data-test="source"
    ><ProviderName :id="provider"
  /></LinkBadge>
  <SourceBadge v-else :source="{ provider, manga_id: '', title: title ?? '', current: false }" />
</template>

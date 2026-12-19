<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import ProviderName from '@/components/ProviderName.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { IDLookupPlan } from './types'

const { t } = useI18n()

// looking up the manga ids of chapters (kind id-lookup): per site its chapters and mangas,
// the sites that can't be asked and why
defineProps<{ detail: IDLookupPlan }>()
const cant = (why: string) =>
  why === 'not_installed'
    ? t('plan.id_lookup.not_installed')
    : why === 'unsupported'
      ? t('plan.id_lookup.unsupported')
      : why
</script>

<template>
  <PlanCounts v-if="detail.chapters" :parts="[t('plan.id_lookup.looked_up_n', detail.chapters)]" />
  <PlanRows v-if="detail.providers.length">
    <PlanRow v-for="p in detail.providers" :key="p.provider" data-test="id-lookup-row">
      <template #title><ProviderName :id="p.provider" icon /></template>
      <template #badges>
        <span class="badge text-bg-light border">{{
          t('plan.id_lookup.chapters_in', {
            chapters: p.chapters,
            mangas: t('plan.mangas_n', p.mangas)
          })
        }}</span>
        <span v-if="p.cant_look_up" class="badge text-bg-warning" :title="p.cant_look_up">{{
          t('plan.id_lookup.skipped', { why: cant(p.cant_look_up) })
        }}</span>
        <span v-else class="badge text-bg-info">{{ t('plan.id_lookup.looked_up') }}</span>
      </template>
    </PlanRow>
  </PlanRows>
</template>

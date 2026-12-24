<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { coverFileURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import CoverMeta from '@/components/CoverMeta.vue'
import HelpText from '@/components/HelpText.vue'
import { num, size } from '@/composables/format'
import PlanCounts from './PlanCounts.vue'
import PlanRows from './PlanRows.vue'
import type { CoverDeleteDetail } from './types'

const { t } = useI18n()

// a cover delete (kind cover-delete): how much goes, then each cover as the Covers tab has it
defineProps<{ detail: CoverDeleteDetail }>()
</script>

<template>
  <PlanCounts
    v-if="detail.covers.length"
    :parts="[
      t('plan.cover.to_trash', detail.covers.length),
      size(detail.covers.reduce((n, d) => n + d.cover.size, 0))
    ]"
  />
  <PlanRows data-test="cover-delete-plan">
    <li
      v-for="d in detail.covers"
      :key="d.cover.id"
      class="list-group-item d-flex align-items-center gap-3 px-2 py-2"
      data-test="cover-delete"
    >
      <CoverImg
        :class="detail.covers.length === 1 ? 'one' : ''"
        size="pick"
        :src="coverFileURL(detail.manga, d.cover.id)"
      />
      <div class="min-w-0">
        <CoverMeta :cover="d.cover" :main="!!d.main_of?.length" />
        <div v-if="d.used_by?.length" class="text-secondary">
          <i class="bi bi-journal-bookmark me-1" />{{
            t('plan.cover.used_by', { volumes: d.used_by.map(num).join(', ') }, d.used_by.length)
          }}
        </div>
      </div>
    </li>
  </PlanRows>
  <HelpText v-if="detail.covers.length" class="mt-0">{{ t('plan.cover.delete_note') }}</HelpText>
</template>

<style scoped>
.one {
  width: 8rem;
}
</style>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { PlanView } from './views'
import type { HealthFixResult } from './types'
import { tCode } from '@/i18n'

const { t } = useI18n()

// a health finding's fix (kind health-fix): the plan of the change it makes, in that
// change's own view (several: one each), or the watch it changes
const props = defineProps<{ detail: HealthFixResult; views: Record<string, PlanView> }>()
const inner = computed(() => (props.detail.change ? props.views[props.detail.change] : undefined))
// a link's detail is an object: a list of them is the backups fix's several links (other
// kinds' details may be lists themselves: forget, approve)
const details = computed(() => {
  const d = props.detail.detail
  if (d == null) return []
  return props.detail.change === 'link' && Array.isArray(d) ? d : [d]
})
const w = computed(() => props.detail.watch)
const action = computed(() => {
  if (props.detail.kind === 'resume') return t('plan.health_fix.resumed')
  if (props.detail.kind === 'watch') return t('plan.health_fix.watched')
  if (!w.value?.mark) return t('plan.health_fix.hold_cleared')
  if (w.value.mark === 'provider') return t('plan.health_fix.needs_provider')
  return w.value.hold === w.value.mark
    ? t('plan.health_fix.kept_on_hold', { mark: w.value.mark })
    : t('plan.health_fix.on_hold', { mark: w.value.mark })
})
</script>

<template>
  <template v-if="inner && details.length">
    <component
      :is="inner.component"
      v-for="(d, i) in details"
      :key="i"
      :detail="d"
      v-bind="inner.props"
    />
  </template>
  <PlanRows v-else-if="w">
    <PlanRow :title="w.title" data-test="health-fix-watch">
      <template #badges
        ><span class="badge text-bg-info">{{ action }}</span></template
      >
      <PlanFact :label="t('common.provider')"
        ><ProviderName :id="w.provider" icon />
        <span v-if="w.manga_id" class="text-secondary">{{ w.manga_id }}</span></PlanFact
      >
      <PlanFact v-if="detail.kind === 'watch'" :label="t('plan.health_fix.first_check')">{{
        t('plan.health_fix.first_check_downloads')
      }}</PlanFact>
      <PlanFact
        v-else-if="w.mark && w.mark !== 'provider' && w.hold !== w.mark"
        :label="t('plan.health_fix.then')"
        >{{ t('plan.health_fix.checked_once_more') }}</PlanFact
      >
      <PlanFact v-else-if="w.mark === 'provider'" :label="t('plan.health_fix.then')">{{
        t('plan.health_fix.not_checked_until_relinked')
      }}</PlanFact>
    </PlanRow>
  </PlanRows>
  <p v-else-if="detail.message" class="text-secondary small">
    {{ tCode(detail.message_code, detail.message_args, detail.message) }}
  </p>
</template>

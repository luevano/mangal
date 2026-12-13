<script setup lang="ts">
import { computed } from 'vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { PlanView } from './views'
import type { HealthFixResult } from './types'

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
  if (props.detail.kind === 'resume') return 'resumed'
  if (props.detail.kind === 'watch') return 'watched'
  if (!w.value?.mark) return 'marks cleared'
  if (w.value.mark === 'provider') return 'needs a new provider'
  return w.value.hold === w.value.mark ? `kept on hold: ${w.value.mark}` : `on hold: ${w.value.mark}`
})
</script>

<template>
  <template v-if="inner && details.length">
    <component :is="inner.component" v-for="(d, i) in details" :key="i" :detail="d" v-bind="inner.props" />
  </template>
  <PlanRows v-else-if="w">
    <PlanRow :title="w.title" data-test="health-fix-watch">
      <template #badges><span class="badge text-bg-info">{{ action }}</span></template>
      <PlanFact label="Provider"><ProviderName :id="w.provider" icon /> <span v-if="w.manga_id" class="text-secondary">{{ w.manga_id }}</span></PlanFact>
      <PlanFact v-if="detail.kind === 'watch'" label="First check">downloads the chapters after the library's last</PlanFact>
      <PlanFact v-else-if="w.mark && w.mark !== 'provider' && w.hold !== w.mark" label="Then">checked once more, then paused</PlanFact>
      <PlanFact v-else-if="w.mark === 'provider'" label="Then">not checked until re-linked</PlanFact>
    </PlanRow>
  </PlanRows>
  <p v-else-if="detail.message" class="text-secondary small">{{ detail.message }}</p>
</template>

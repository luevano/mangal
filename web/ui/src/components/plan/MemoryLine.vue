<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Memory } from '@/api/schemas'
import HelpText from '@/components/HelpText.vue'
import InfoTip from '@/components/InfoTip.vue'
import SettingLink from '@/components/SettingLink.vue'
import { size } from '@/composables/format'
import { memoryMode, memoryNote } from '@/composables/processing'
import { useStatus } from '@/stores/status'
import PlanFact from './PlanFact.vue'
import { tCode } from '@/i18n'

const { t } = useI18n()

// a plan's memory line (repack, processing, version fetch): how the run goes, in memory or
// streamed, its estimate, or why it can't run; "Change" to download.process.memory_limit
defineProps<{ memory: Memory }>()
const st = useStatus()
const key = 'download.process.memory_limit'
</script>

<template>
  <PlanFact :label="t('plan.memory.memory')" data-test="memory-line">
    <span v-if="memory.blocked" class="text-danger" data-test="memory-blocked"
      ><i class="bi bi-exclamation-triangle me-1" />{{
        t('plan.memory.too_big', {
          why: tCode(memory.blocked_code, memory.blocked_args, memory.blocked)
        })
      }}</span
    >
    <template v-else>
      <span
        class="badge"
        :class="memory.stream ? 'text-bg-warning' : 'text-bg-light border'"
        data-test="memory-mode"
        >{{ memoryMode(memory) }}</span
      >
      <span>{{
        t('plan.memory.about', { size: size(memory.stream ? memory.streamed : memory.bytes) })
      }}</span>
      <span v-if="memory.available" class="text-secondary">{{
        t('plan.memory.of_available', { size: size(memory.available) })
      }}</span>
      <InfoTip :text="memoryNote({}, memory)" />
    </template>
    <SettingLink :setting="key" data-test="memory-change">{{
      t('plan.memory.change')
    }}</SettingLink>
    <HelpText v-if="!st.allows('PUT /v1/config/{key}')" class="mt-0">{{
      t('plan.memory.ask_admin', { key })
    }}</HelpText>
  </PlanFact>
</template>

<script setup lang="ts">
import type { Memory } from '@/api/schemas'
import HelpText from '@/components/HelpText.vue'
import InfoTip from '@/components/InfoTip.vue'
import SettingLink from '@/components/SettingLink.vue'
import { size } from '@/composables/format'
import { memoryMode, memoryNote } from '@/composables/processing'
import { useStatus } from '@/stores/status'
import PlanFact from './PlanFact.vue'

// a plan's memory line (repack, processing, version fetch): how the run goes, in memory or
// streamed, its estimate, or why it can't run; "Change" to download.process.memory_limit
defineProps<{ memory: Memory }>()
const st = useStatus()
const key = 'download.process.memory_limit'
</script>

<template>
  <PlanFact label="Memory" data-test="memory-line">
    <span v-if="memory.blocked" class="text-danger" data-test="memory-blocked"><i class="bi bi-exclamation-triangle me-1" />Too big: {{ memory.blocked }}</span>
    <template v-else>
      <span class="badge" :class="memory.stream ? 'text-bg-warning' : 'text-bg-light border'" data-test="memory-mode">{{ memoryMode(memory) }}</span>
      <span>about {{ size(memory.stream ? memory.streamed : memory.bytes) }}</span>
      <span v-if="memory.available" class="text-secondary">of {{ size(memory.available) }} available</span>
      <InfoTip :text="memoryNote({}, memory)" />
    </template>
    <SettingLink :setting="key" data-test="memory-change">Change</SettingLink>
    <HelpText v-if="!st.allows('PUT /v1/config/{key}')" class="mt-0">Ask an admin to change {{ key }}</HelpText>
  </PlanFact>
</template>

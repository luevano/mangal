<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import TimeText from '@/components/TimeText.vue'
import BeforeAfter from './BeforeAfter.vue'
import FileChip from '@/components/FileChip.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, type UndoPlan } from './types'

const { t } = useI18n()

// undoing an operation (kind undo): the operation, each file step undone (moved back,
// restored, removed) or why not, and newer operations it goes past
const props = defineProps<{ detail: UndoPlan }>()
const done = computed(() =>
  (props.detail.Steps ?? []).filter((s) => s.Action !== 'nothing to do' && s.Action !== 'blocked')
)
const badge = (a: string) =>
  a === 'blocked'
    ? 'text-bg-danger'
    : a === 'nothing to do'
      ? 'text-bg-light border'
      : 'text-bg-info'
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.undo.undone', { n: done.length }),
      detail.Steps &&
        detail.Steps.length > done.length &&
        t('plan.undo.not', { n: detail.Steps.length - done.length }),
      t('plan.undo.database')
    ]"
  />
  <PlanRows>
    <PlanRow :title="detail.Op.Summary">
      <template #badges
        ><span class="badge text-bg-light border">{{ detail.Op.Kind }}</span
        ><TimeText :at="detail.Op.Started"
      /></template>
    </PlanRow>
    <PlanRow
      v-if="detail.Steps?.length"
      expandable
      :title="t('plan.undo.steps', { n: detail.Steps.length })"
    >
      <ul class="list-unstyled mb-0">
        <li
          v-for="(s, i) in detail.Steps"
          :key="i"
          class="d-flex flex-wrap gap-1 align-items-center"
        >
          <span class="badge" :class="badge(s.Action)">{{ s.Action }}</span>
          <BeforeAfter
            v-if="s.Step.Kind === 'move'"
            files
            :from="base(s.Step.Dest)"
            :to="base(s.Step.Path)"
          />
          <FileChip v-else :path="base(s.Step.Path)" />
          <span v-if="s.Reason" class="text-secondary">{{ s.Reason }}</span>
        </li>
      </ul>
    </PlanRow>
    <PlanRow v-for="o in detail.Newer ?? []" :key="o.ID" :title="o.Summary">
      <template #badges
        ><span class="badge text-bg-warning">{{ t('plan.undo.newer') }}</span
        ><TimeText :at="o.Started"
      /></template>
    </PlanRow>
  </PlanRows>
</template>

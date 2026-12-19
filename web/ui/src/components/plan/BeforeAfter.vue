<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import MarkedChange from '@/components/MarkedChange.vue'

const { t } = useI18n()

// a value before → after, the part that changes marked; files shows them as file chips.
// Without a from it's only the new value, the same both sides only once ("stays").
const props = defineProps<{
  from?: string | null
  to?: string | null
  files?: boolean
  none?: string
}>()
const same = () => props.from === props.to
</script>

<template>
  <span class="before-after" data-test="before-after">
    <template v-if="from && !same()">
      <FileChip v-if="files" :path="from" gone />
      <span v-else class="text-secondary">{{ from }}</span>
      <i class="bi bi-arrow-right mx-1 text-secondary" />
    </template>
    <template v-if="to">
      <FileChip v-if="files" :path="to"
        ><MarkedChange v-if="from && !same()" :from="from" :to="to" /><template v-else>{{
          to
        }}</template></FileChip
      >
      <span v-else
        ><MarkedChange v-if="from && !same()" :from="from" :to="to" /><template v-else>{{
          to
        }}</template></span
      >
    </template>
    <span v-else class="text-secondary fst-italic">{{ none ?? t('plan.none') }}</span>
    <span v-if="from && same()" class="text-secondary ms-1">{{ t('plan.stays') }}</span>
  </span>
</template>

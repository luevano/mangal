<script setup lang="ts">
import SiteText from '@/components/SiteText.vue'
import { useI18n } from 'vue-i18n'

// a part of a ChangeTable: its label, what it is now and after (slots); same: it stays, said
// once
defineProps<{ label: string; same?: boolean }>()
const { t } = useI18n()
</script>

<template>
  <tr data-test="change-row">
    <td class="col-fit at-number text-secondary pe-3"><SiteText :text="label" /></td>
    <td class="at-own"><slot name="now" /></td>
    <td class="col-fit at-mark text-secondary"><i v-if="!same" class="bi bi-arrow-right" /></td>
    <td class="at-theirs">
      <span v-if="same" class="text-secondary">{{ t('plan.same') }}</span
      ><slot v-else name="after" />
    </td>
  </tr>
</template>

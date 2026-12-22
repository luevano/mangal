<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PickBox from '@/components/PickBox.vue'
import ProviderName from '@/components/ProviderName.vue'

defineOptions({ inheritAttrs: false })
// a side of a plan's table, its column's head: whose names they are, a box (pick) that takes
// every one of them; without a provider, the slot's text
defineProps<{
  provider?: string
  pick?: boolean
  group: string
  checked?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ pick: [] }>()
const { t } = useI18n()
</script>

<template>
  <PickBox
    v-if="pick"
    v-bind="$attrs"
    :group="group"
    :checked="!!checked"
    :disabled="disabled"
    :tip="t('plan.fetch.names_tip')"
    @pick="emit('pick')"
    ><slot
      ><span class="d-none d-sm-inline me-2">{{ t('plan.fetch.names_from') }} </span
      ><ProviderName :id="provider!" icon /></slot
  ></PickBox>
  <slot v-else><ProviderName :id="provider!" icon /></slot>
</template>

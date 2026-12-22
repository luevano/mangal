<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PickBox from '@/components/PickBox.vue'

// a chapter's name on one side of a plan's table: a box while there's one to pick, else only
// the name, lined up with the ones in boxes
defineProps<{
  name?: string
  pick?: boolean
  group: string
  checked?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ pick: [] }>()
const { t } = useI18n()
const NONE = '–'
</script>

<template>
  <PickBox v-if="pick" :group="group" :checked="!!checked" :disabled="disabled" @pick="emit('pick')"
    ><template v-if="name">{{ name }}</template
    ><em v-else>{{ t('plan.fetch.no_name') }}</em></PickBox
  >
  <span v-else class="name-only">{{ name || NONE }}</span>
</template>

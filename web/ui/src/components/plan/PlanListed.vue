<script setup lang="ts">
import { computed } from 'vue'
import ListedAge from '@/components/ListedAge.vue'
import { useListed } from '@/composables/providerChapters'
import { usePlan } from '@/stores/plan'
import type { FillPlan } from './types'

// when the provider's chapter list a plan comes from was listed, and its refresh: the plan
// again with that list asked of the site
const props = defineProps<{ provider: string; listed?: FillPlan['listed'] }>()
const plan = usePlan()
const data = computed(() => props.listed?.find((l) => l.provider === props.provider))
const expires = computed(() => data.value?.expires)
const found = {
  data,
  ...useListed(
    computed(() => data.value?.at),
    expires
  ),
  expires,
  cache: computed(() => data.value?.cache),
  loading: computed(() => plan.refreshing === props.provider),
  busy: computed(() => !!plan.refreshing),
  get: () => plan.refresh(props.provider)
}
</script>

<template>
  <ListedAge v-if="data && plan.spec?.again && plan.step === 'review'" :found="found" />
</template>

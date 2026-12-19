<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MangaRef } from '@/api/schemas'
import MangaChip from '@/components/MangaChip.vue'
import { nested, refArgs } from '@/i18n'

// a server text sent as a code (tCode's): its args' n the plural count, the args naming a
// library manga (manga, keep, other) shown as its reference when refs has it; the server's
// English when this UI doesn't know the code
const props = defineProps<{
  code?: string
  args?: Record<string, string>
  english?: string
  refs?: MangaRef[]
}>()
const { te } = useI18n()
const known = computed(() => !!props.code && te(props.code))
const named = computed(() => nested(props.args))
const plural = computed(() => (named.value.n !== undefined ? Number(named.value.n) : undefined))
// the arg is the id, or a reference as the server prints it ("#11 slug")
const refOf = (k: string) =>
  refArgs.includes(k)
    ? props.refs?.find((r) => String(r.id) === named.value[k]?.replace(/^#(\d+)( .*)?$/, '$1'))
    : undefined
</script>

<template>
  <i18n-t v-if="known" :keypath="code!" :plural="plural" tag="span" scope="global">
    <template v-for="(v, k) in named" :key="k" #[k]>
      <MangaChip v-if="refOf(String(k))" v-bind="refOf(String(k))!" />
      <template v-else>{{ v }}</template>
    </template>
  </i18n-t>
  <span v-else>{{ english }}</span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { change } from '@/api/changes'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

// merges library mangas into the one that stays: the plan (all: every one of them, in one
// operation)
interface Named {
  id: number
  title: string
}
const props = defineProps<{ keep: Named; others: Named[]; all?: boolean }>()
const { t } = useI18n()
const st = useStatus()
function merge() {
  const [other, ...more] = props.others
  if (!other) return
  usePlan().open({
    title: more.length
      ? t('duplicates.merge_all_title', { n: props.others.length, keep: props.keep.title })
      : t('duplicates.merge_title', { other: other.title, keep: props.keep.title }),
    verb: t('plan.verb.merge'),
    run: change('POST', '/library/merge', {
      keep: props.keep.id,
      other: other.id,
      ...(more.length ? { others: more.map((m) => m.id) } : {})
    })
  })
}
</script>

<template>
  <button
    v-if="st.allows('POST /v1/library/merge')"
    type="button"
    class="opens btn btn-sm btn-outline-primary py-0 text-nowrap"
    :data-test="all ? 'merge-all' : 'merge-into'"
    @click="merge"
  >
    {{ all ? t('duplicates.merge_all') : t('duplicates.merge') }}
  </button>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import FileChip from '@/components/FileChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import SettingLink from '@/components/SettingLink.vue'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import PlanFact from './PlanFact.vue'
import type { Outcome } from './types'

const { t } = useI18n()

// why a new source lands where it does (core's library.Outcome, the same for a change of
// source, an add and the Sources fix): a short line per reason, a Change button to the
// setting it depends on; named from the provider's title: "Bind metadata first" for a
// library manga (its page's bind search)
const props = defineProps<{ outcome: Outcome; manga?: number }>()
const p = usePlan()
const st = useStatus()
const router = useRouter()
function bindFirst() {
  p.close()
  void router.push({ name: 'library-manga', params: { id: props.manga }, query: { bind: '1' } })
}
</script>

<template>
  <PlanFact :label="t('plan.outcome.why')">
    <span class="d-flex flex-column gap-1" data-test="outcome-reasons">
      <span
        v-for="r in outcome.reasons"
        :key="r.code"
        class="d-flex flex-wrap gap-1 align-items-center"
        :data-test="`reason-${r.code}`"
      >
        <template v-if="r.code === 'provider_dir'"
          >{{ t('plan.outcome.provider_dir') }} <FileChip :path="outcome.provider_dir ?? ''"
        /></template>
        <template v-else-if="r.code === 'provider_name'">{{
          t('plan.outcome.provider_name')
        }}</template>
        <template v-else-if="r.code === 'no_provider_dir'">{{
          t('plan.outcome.no_provider_dir')
        }}</template>
        <template v-else-if="r.code === 'name_metadata'">
          {{ t('plan.outcome.name_metadata') }}
          <MetaIDBadge
            v-if="outcome.metadata"
            :source="outcome.metadata.code"
            :id="outcome.metadata.raw"
          />
        </template>
        <template v-else-if="r.code === 'name_fallback'">{{
          t('plan.outcome.name_fallback')
        }}</template>
        <template v-else-if="r.code === 'source_only'">{{
          t('plan.outcome.source_only')
        }}</template>
        <template v-else-if="r.code === 'extra_source'">{{
          t('plan.outcome.extra_source')
        }}</template>
        <template v-else>{{ r.code }}</template>
        <span v-if="r.key" @click="p.close()"
          ><SettingLink :setting="r.key" data-test="outcome-change">{{
            t('plan.memory.change')
          }}</SettingLink></span
        >
        <button
          v-if="r.code === 'name_fallback' && manga && st.allows('POST /v1/library/links')"
          type="button"
          class="opens btn btn-outline-secondary btn-sm py-0"
          data-test="bind-first"
          @click="bindFirst"
        >
          {{ t('plan.outcome.bind_first') }}
        </button>
      </span>
    </span>
  </PlanFact>
</template>

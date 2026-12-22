<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import ProviderName from '@/components/ProviderName.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import FileChip from '@/components/FileChip.vue'
import HelpText from '@/components/HelpText.vue'
import MemoryLine from './MemoryLine.vue'
import PlanCounts from './PlanCounts.vue'
import PlanListed from './PlanListed.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { chapterNumber, type FillPlan } from './types'
import { stepBadges } from '@/composables/processing'
import { useSelection } from '@/composables/useSelection'
import { pdfHelp } from '@/composables/versions'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

type Chapter = FillPlan['found'][number]

// getting chapters from another provider (kinds fill and version-fetch, the API's FillPlan):
// per chapter this chapter → the other provider's, the ones it doesn't have, the ones here
const props = defineProps<{ detail: FillPlan; versions?: boolean }>()
const title = (c: Chapter) => {
  const n = chapterNumber(c.number)
  const name = c.title ? t('plan.chapter_titled', { n, title: c.title }) : t('plan.chapter', { n })
  // its volume when the number alone doesn't say which
  const twice = [...props.detail.found, ...props.detail.not_found].some(
    (o) => o.number === c.number && o.volume !== c.volume
  )
  return twice && c.volume
    ? `${t('chapters.column.volume')} ${chapterNumber(c.volume)} · ${name}`
    : name
}
const from = () => props.detail.from ?? ''
// a fill: the manga's own provider was asked which ones it's missing
const ours = computed(
  () => !props.versions && props.detail.provider !== props.detail.from && !!props.detail.listed
)

// which ones to get: every one ticked at first, the ticked ones sent when it applies
const plan = usePlan()
// a number may be in two volumes
const position = (c: Chapter) => `v${c.volume ?? 0}:${c.number}`
const sel = useSelection(
  computed(() => props.detail.found),
  position
)
const canPick = computed(() => !!plan.spec?.pick && props.detail.found.length > 1)
watch(
  () => props.detail.found,
  // refreshed: the ones unticked stay so
  (found, was) => {
    const off = new Set(was?.filter((c) => !sel.has(c)).map(position))
    sel.set(found.filter((c) => !off.has(position(c))))
  },
  { immediate: true }
)
watch(sel.selected, () => {
  const pick = plan.spec?.pick
  if (!pick) return
  const some = sel.allSelected.value ? undefined : props.detail.found.filter(sel.has)
  pick.numbers = some?.map((c) => c.number)
  pick.positions = some?.map(position)
})
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.fetch.to_get', { n: detail.found.length }),
      detail.not_found.length && t('plan.fetch.not_there', { n: detail.not_found.length }),
      detail.downloaded.length && t('plan.fetch.here_already_n', { n: detail.downloaded.length })
    ]"
  />
  <div class="small mb-2 d-flex flex-wrap gap-1 align-items-center" data-test="fetch-from">
    <span class="text-secondary">{{ t('plan.fetch.from') }}</span>
    <ProviderName v-if="from()" :id="from()" icon />
    <span v-if="detail.from_manga_title">“{{ detail.from_manga_title }}”</span>
    <PlanListed v-if="from()" class="ms-1" :provider="from()" :listed="detail.listed" />
    <!-- then the manga they're for, a line of its own when it has a list too -->
    <span v-if="ours" class="w-100" />
    <template v-if="!versions && detail.folder"
      ><span class="text-secondary">{{ t('plan.fetch.into') }}</span>
      <ProviderName v-if="ours" :id="detail.provider" icon />
      <FileChip :path="detail.folder" />
      <PlanListed v-if="ours" class="ms-1" :provider="detail.provider" :listed="detail.listed"
    /></template>
    <!-- a download's: what the server will do (the manga's processing, else the default) -->
    <DownloadProcessingBadge
      v-if="!versions"
      class="ms-2"
      :provider="detail.provider"
      :manga-id="detail.manga_id"
    />
    <span v-if="versions" class="text-secondary ms-2">{{ t('plan.fetch.as') }}</span>
    <span
      v-if="versions"
      class="badge"
      :class="detail.format === 'PDF' ? 'text-bg-warning' : 'text-bg-secondary'"
      data-test="fetch-format"
      >{{ detail.format }}</span
    >
    <template v-if="versions && detail.processing">
      <span class="text-secondary ms-2">{{ t('plan.fetch.then') }}</span>
      <span v-if="detail.processing_profile" class="fw-semibold">{{
        detail.processing_profile
      }}</span>
      <span
        v-for="b in stepBadges(detail.processing)"
        :key="b"
        class="badge text-bg-info"
        data-test="fetch-step"
        >{{ b }}</span
      >
    </template>
  </div>
  <MemoryLine v-if="detail.memory" :memory="detail.memory" />
  <HelpText
    v-if="versions && (detail.no_pages || detail.format === 'PDF')"
    data-test="fetch-pdf-note"
    >{{ pdfHelp }}</HelpText
  >
  <div v-if="canPick" class="form-check small ms-2 mb-1">
    <SelectAllCheckbox id="fetch-all" :sel="sel" :disabled="plan.step !== 'review'" />
    <label class="form-check-label" for="fetch-all" data-test="fetch-picked">{{
      t('plan.fetch.picked', { n: sel.selected.value.size, total: detail.found.length })
    }}</label>
  </div>
  <PlanRows>
    <PlanRow
      v-for="c in detail.found"
      :key="'f' + position(c)"
      :title="title(c)"
      :class="{ 'fetch-off': canPick && !sel.has(c) }"
      data-test="fetch-row"
    >
      <template v-if="canPick" #title>
        <div class="form-check mb-0">
          <input
            :id="`fetch-${position(c)}`"
            class="form-check-input"
            type="checkbox"
            :checked="sel.has(c)"
            :disabled="plan.step !== 'review'"
            @change="sel.toggle(c)"
          />
          <label class="form-check-label" :for="`fetch-${position(c)}`">{{ title(c) }}</label>
        </div>
      </template>
      <template #badges>
        <span v-if="c.from_title" class="text-secondary"
          ><i class="bi bi-arrow-left me-1" />“{{ c.from_title }}”</span
        >
        <span class="badge" :class="versions ? 'text-bg-info' : 'text-bg-success'">{{
          versions ? t('plan.fetch.as_version') : t('plan.fetch.download')
        }}</span>
      </template>
    </PlanRow>
    <PlanRow v-for="c in detail.not_found" :key="'n' + position(c)" :title="title(c)">
      <template #badges
        ><span class="badge text-bg-warning"
          >{{ t('plan.fetch.not_on') }} <ProviderName v-if="from()" :id="from()" /><template
            v-else
            >{{ t('plan.fetch.the_other_provider') }}</template
          ></span
        ></template
      >
    </PlanRow>
    <PlanRow v-for="c in detail.downloaded" :key="'d' + c.number" :title="title(c)">
      <template #badges
        ><span class="badge text-bg-light border">{{
          t('plan.fetch.here_already')
        }}</span></template
      >
    </PlanRow>
  </PlanRows>
</template>

<style scoped>
.fetch-off :deep(.badge),
.fetch-off :deep(.form-check-label) {
  opacity: 0.6;
}
</style>

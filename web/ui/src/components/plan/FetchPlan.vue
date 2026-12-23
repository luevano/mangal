<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import ProviderName from '@/components/ProviderName.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import FolderPath from '@/components/FolderPath.vue'
import HelpText from '@/components/HelpText.vue'
import MemoryLine from './MemoryLine.vue'
import NameCell from './NameCell.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanFacts from './PlanFacts.vue'
import PlanListed from './PlanListed.vue'
import PlanSource from './PlanSource.vue'
import SideHead from './SideHead.vue'
import { chapterNumber, type FillPlan } from './types'
import { nameMark, useNamePicks } from '@/composables/names'
import { stepBadges } from '@/composables/processing'
import { useSelection } from '@/composables/useSelection'
import { pdfHelp } from '@/composables/versions'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

type Chapter = FillPlan['found'][number]

// getting chapters from another provider (kinds fill and version-fetch, the API's FillPlan), or
// the manga's own (download-missing): a table, a column per side under its name, matched by
// number; a chapter's name is only what its file is called
const props = defineProps<{ detail: FillPlan; versions?: boolean }>()
// its volume when the number alone doesn't say which
const twice = (c: Chapter) =>
  !!c.volume &&
  // a restarted number's other volume may be in the library only
  (!!props.detail.extra?.some((o) => o.number === c.number) ||
    [...props.detail.found, ...props.detail.not_found].some(
      (o) => o.number === c.number && o.volume !== c.volume
    ))
const from = () => props.detail.from ?? ''
// numbers that restart each volume: what the switch adds
const extras = computed(() =>
  (props.detail.extra ?? [])
    .map(
      (c) =>
        `${t('chapters.column.volume')} ${chapterNumber(c.volume ?? 0)} · ${chapterNumber(c.number)}`
    )
    .join(', ')
)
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

// the other side's names, when there's another side
const theirs = computed(() => props.versions || from() !== props.detail.provider)
// absent: it has none, unless the title is only one side's
const own = (c: Chapter) =>
  c.own_title ?? (!props.versions && c.from_title === c.title ? '' : c.title)
// a fill's names, picked per chapter or a whole side: the plan's at first (the manga's own
// provider's, one that's only the number giving way to the other's)
const canName = (c: Chapter) =>
  !!plan.spec?.pick && !props.versions && !!own(c) && !!c.from_title && own(c) !== c.from_title
const planned = (c: Chapter) => !!c.from_title && c.title === c.from_title && own(c) !== c.title
const { isTheirs, nameable, setName, setSide, isSide, changed } = useNamePicks(
  computed(() => props.detail.found),
  { key: position, can: canName, planned, plain: (c) => !!c.from_plain, gives: planned }
)
watch(
  () => (changed.value ? props.detail.found.filter(isTheirs) : undefined),
  (theirs) => {
    if (plan.spec?.pick) plan.spec.pick.titles = theirs?.map((c) => c.number)
  }
)
const sides = computed(() => [
  { other: false, provider: props.detail.provider },
  ...(theirs.value ? [{ other: true, provider: from() }] : [])
])
// versions are named by nothing: only an arrow from the source
const mark = (c: Chapter) => (props.versions ? '' : nameMark(own(c), c.from_title))
</script>

<template>
  <PlanFacts data-test="fetch-from">
    <PlanFact v-if="from()" :label="t('plan.fetch.from')">
      <PlanSource :id="detail.from_manga_id" :provider="from()" :title="detail.from_manga_title" />
      <!-- another title there: worth a look before getting them -->
      <span v-if="detail.from_manga_title && detail.from_manga_title !== detail.manga_title"
        >“{{ detail.from_manga_title }}”</span
      >
      <PlanListed :provider="from()" :listed="detail.listed" />
    </PlanFact>
    <template v-if="!versions">
      <PlanFact :label="t('plan.fetch.into')">
        <PlanSource
          v-if="theirs"
          :id="detail.manga_id"
          :provider="detail.provider"
          :title="detail.manga_title"
        />
        <PlanListed v-if="ours" :provider="detail.provider" :listed="detail.listed" />
        <!-- what the server will do (the manga's processing, else the default) -->
        <DownloadProcessingBadge :provider="detail.provider" :manga-id="detail.manga_id" />
      </PlanFact>
      <PlanFact v-if="detail.folder" label=""
        ><FolderPath :path="detail.folder" :short="detail.library_path"
      /></PlanFact>
    </template>
    <PlanFact v-else :label="t('plan.fetch.as')">
      <span
        class="badge"
        :class="detail.format === 'PDF' ? 'text-bg-warning' : 'text-bg-secondary'"
        data-test="fetch-format"
        >{{ detail.format }}</span
      >
      <template v-if="detail.processing">
        <span class="text-secondary">{{ t('plan.fetch.then') }}</span>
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
    </PlanFact>
  </PlanFacts>
  <div v-if="detail.extra?.length" class="small mb-2" data-test="by-volume">
    <div class="form-check form-switch mb-0">
      <input
        id="fetch-by-volume"
        class="form-check-input"
        type="checkbox"
        role="switch"
        :checked="!!plan.spec?.choice?.by_volume"
        :disabled="plan.step !== 'review'"
        @change="plan.choose({ by_volume: !plan.spec?.choice?.by_volume })"
      />
      <label class="form-check-label" for="fetch-by-volume">{{ t('plan.fetch.by_volume') }}</label>
    </div>
    <div class="text-secondary">
      {{ t('plan.fetch.by_volume_adds', { n: detail.extra.length, chapters: extras }) }}
    </div>
  </div>
  <MemoryLine v-if="detail.memory" :memory="detail.memory" />
  <HelpText
    v-if="versions && (detail.no_pages || detail.format === 'PDF')"
    data-test="fetch-pdf-note"
    >{{ pdfHelp }}</HelpText
  >
  <PlanCounts
    class="mb-1"
    :parts="[
      canPick
        ? t('plan.fetch.picked', { n: sel.selected.value.size, total: detail.found.length })
        : t('plan.fetch.to_get', { n: detail.found.length }),
      detail.not_found.length && t('plan.fetch.not_there', { n: detail.not_found.length }),
      detail.downloaded.length && t('plan.fetch.here_already_n', { n: detail.downloaded.length })
    ]"
  />
  <table
    v-if="detail.found.length + detail.not_found.length + detail.downloaded.length"
    class="table table-sm small align-middle mb-0 side-table"
  >
    <thead>
      <tr>
        <th v-if="canPick" class="col-fit">
          <SelectAllCheckbox :sel="sel" :disabled="plan.step !== 'review'" />
        </th>
        <th class="col-fit at-number text-end pe-sm-3">#</th>
        <template v-for="side in sides" :key="side.provider">
          <th v-if="side.other" class="col-fit at-mark" />
          <th :class="side.other ? 'at-theirs' : 'at-own'">
            <SideHead
              :provider="side.provider"
              :pick="!!nameable.length"
              group="fetch-side"
              :checked="isSide(side.other)"
              :disabled="plan.step !== 'review'"
              :data-test="`fetch-names-${side.other ? 'from' : 'own'}`"
              @pick="setSide(side.other)"
              ><template v-if="versions && !side.other" #default>{{
                t('plan.fetch.in_library')
              }}</template></SideHead
            >
          </th>
        </template>
        <th class="col-fit" />
      </tr>
    </thead>
    <tbody>
      <tr
        v-for="c in detail.found"
        :key="'f' + position(c)"
        :class="{ 'side-off': canPick && !sel.has(c) }"
        data-test="fetch-row"
      >
        <td v-if="canPick" class="col-fit">
          <input
            :id="`fetch-${position(c)}`"
            class="form-check-input"
            type="checkbox"
            :checked="sel.has(c)"
            :disabled="plan.step !== 'review'"
            @change="sel.toggle(c)"
          />
        </td>
        <td class="col-fit at-number text-end pe-sm-3">
          <label :for="`fetch-${position(c)}`"
            ><span v-if="twice(c)" class="text-secondary"
              >{{ t('chapters.column.volume') }} {{ chapterNumber(c.volume!) }} · </span
            >{{ chapterNumber(c.number) }}</label
          >
        </td>
        <template v-for="side in sides" :key="side.provider">
          <td v-if="side.other" class="col-fit at-mark text-center text-secondary">
            <i v-if="versions" class="bi bi-arrow-left" />
            <span
              v-else-if="mark(c)"
              class="fw-bold"
              :title="t(mark(c) === '=' ? 'plan.fetch.same' : 'plan.fetch.alike')"
              data-test="fetch-alike"
              >{{ mark(c) }}</span
            >
          </td>
          <td
            :class="side.other ? 'at-theirs' : 'at-own'"
            :data-test="side.other ? 'fetch-theirs' : 'fetch-own'"
          >
            <NameCell
              :id="canName(c) ? `fetch-name-${position(c)}-${side.other}` : undefined"
              :name="side.other ? c.from_title : own(c)"
              :pick="canName(c)"
              :group="`fetch-name-${position(c)}`"
              :checked="isTheirs(c) === side.other"
              :disabled="plan.step !== 'review'"
              @pick="setName(c, side.other)"
            />
          </td>
        </template>
        <td class="col-fit at-status text-end">
          <span
            class="badge d-none d-sm-inline-block"
            :class="versions ? 'text-bg-info' : 'text-bg-success'"
            >{{ versions ? t('plan.fetch.as_version') : t('plan.fetch.download') }}</span
          >
        </td>
      </tr>
      <tr v-for="c in detail.not_found" :key="'n' + position(c)">
        <td v-if="canPick" />
        <td class="col-fit at-number text-end pe-sm-3">
          <span v-if="twice(c)"
            >{{ t('chapters.column.volume') }} {{ chapterNumber(c.volume!) }} · </span
          >{{ chapterNumber(c.number) }}
        </td>
        <td>
          <NameCell :name="c.title" group="" />
        </td>
        <template v-if="theirs"
          ><td />
          <td
        /></template>
        <td class="at-status text-end">
          <span class="badge text-bg-warning"
            >{{ t('plan.fetch.not_on') }} <ProviderName v-if="from()" :id="from()" plain /><template
              v-else
              >{{ t('plan.fetch.the_other_provider') }}</template
            ></span
          >
        </td>
      </tr>
      <tr v-for="c in detail.downloaded" :key="'d' + c.number">
        <td v-if="canPick" />
        <td class="col-fit at-number text-end pe-sm-3">{{ chapterNumber(c.number) }}</td>
        <td>
          <NameCell :name="c.title" group="" />
        </td>
        <template v-if="theirs"
          ><td />
          <td
        /></template>
        <td class="at-status text-end">
          <span class="badge text-bg-light border">{{ t('plan.fetch.here_already') }}</span>
        </td>
      </tr>
    </tbody>
  </table>
</template>

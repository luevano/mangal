<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import ProviderName from '@/components/ProviderName.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import FolderPath from '@/components/FolderPath.vue'
import HelpText from '@/components/HelpText.vue'
import MenuHead from '@/components/MenuHead.vue'
import SourceBadge from '@/components/SourceBadge.vue'
import MemoryLine from './MemoryLine.vue'
import PlanCounts from './PlanCounts.vue'
import PlanListed from './PlanListed.vue'
import { chapterNumber, type FillPlan } from './types'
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
  [...props.detail.found, ...props.detail.not_found].some(
    (o) => o.number === c.number && o.volume !== c.volume
  )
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

// the other side's names, when there's another side
const theirs = computed(() => props.versions || from() !== props.detail.provider)
// absent: it has none, unless the title is only one side's
const own = (c: Chapter) =>
  c.own_title ?? (!props.versions && c.from_title === c.title ? '' : c.title)
// names that say the same: only the case, the punctuation or a "Chapter 5:" before it differ
const plainName = (name = '') =>
  name
    .replace(/^(chapter|ch|episode|ep)\.?\s*\d+(\.\d+)?\s*[:.–—-]\s*(?=\S)/i, '')
    .normalize('NFKD')
    .toLowerCase()
    .replace(/&/g, 'and')
    .replace(/[^\p{L}\p{N}]/gu, '')
const alike = (c: Chapter) => !!plainName(own(c)) && plainName(own(c)) === plainName(c.from_title)

// a fill's names, picked per chapter or a whole side: the plan's at first (the manga's own
// provider's, one that's only the number giving way to the other's)
const canName = (c: Chapter) =>
  !!plan.spec?.pick && !props.versions && !!own(c) && !!c.from_title && own(c) !== c.from_title
const planned = (c: Chapter) => !!c.from_title && c.title === c.from_title && own(c) !== c.title
const named = ref(new Map<string, boolean>())
const isTheirs = (c: Chapter) => named.value.get(position(c)) ?? planned(c)
const nameable = computed(() => props.detail.found.filter(canName))
const setName = (c: Chapter, other: boolean) => named.value.set(position(c), other)
// a whole side leaves out its names that are only the number
const sideHas = (other: boolean, c: Chapter) => planned(c) || (other && !c.from_plain)
const setSide = (other: boolean) => nameable.value.forEach((c) => setName(c, sideHas(other, c)))
const isSide = (other: boolean) => nameable.value.every((c) => isTheirs(c) === sideHas(other, c))
watch(
  () =>
    nameable.value.some((c) => isTheirs(c) !== planned(c))
      ? props.detail.found.filter(isTheirs)
      : undefined,
  (theirs) => {
    if (plan.spec?.pick) plan.spec.pick.titles = theirs?.map((c) => c.number)
  }
)
const sides = computed(() => [
  { other: false, provider: props.detail.provider },
  ...(theirs.value ? [{ other: true, provider: from() }] : [])
])
const mangaOf = (other: boolean) => {
  const d = props.detail
  const [provider, manga_id = '', title = ''] = other
    ? [from(), d.from_manga_id, d.from_manga_title]
    : [d.provider, d.manga_id, d.manga_title]
  return { provider, manga_id, title, current: false }
}
const marks = { alike: '≈', same: '=' }
</script>

<template>
  <div class="fetch-facts small mb-2" data-test="fetch-from">
    <template v-if="from()">
      <span class="text-secondary">{{ t('plan.fetch.from') }}</span>
      <div class="fetch-fact">
        <SourceBadge :source="mangaOf(true)"
          ><MenuHead
            :label="mangaOf(true).title"
            :value="mangaOf(true).manga_id"
            :copy-label="t('library.source.copy_id')"
          /><RouterLink
            class="dropdown-item"
            target="_blank"
            :to="{
              name: 'provider-manga',
              params: { provider: mangaOf(true).provider, manga: mangaOf(true).manga_id }
            }"
            ><i class="bi bi-broadcast me-2" />{{ t('library.source.provider_page') }}</RouterLink
          ></SourceBadge
        >
        <!-- another title there: worth a look before getting them -->
        <span v-if="detail.from_manga_title && detail.from_manga_title !== detail.manga_title"
          >“{{ detail.from_manga_title }}”</span
        >
        <PlanListed :provider="from()" :listed="detail.listed" />
      </div>
    </template>
    <template v-if="!versions">
      <span class="text-secondary">{{ t('plan.fetch.into') }}</span>
      <div class="fetch-fact">
        <SourceBadge v-if="theirs" :source="mangaOf(false)"
          ><MenuHead
            :label="mangaOf(false).title"
            :value="mangaOf(false).manga_id"
            :copy-label="t('library.source.copy_id')"
          /><RouterLink
            class="dropdown-item"
            target="_blank"
            :to="{
              name: 'provider-manga',
              params: { provider: mangaOf(false).provider, manga: mangaOf(false).manga_id }
            }"
            ><i class="bi bi-broadcast me-2" />{{ t('library.source.provider_page') }}</RouterLink
          ></SourceBadge
        >
        <PlanListed v-if="ours" :provider="detail.provider" :listed="detail.listed" />
        <!-- what the server will do (the manga's processing, else the default) -->
        <DownloadProcessingBadge :provider="detail.provider" :manga-id="detail.manga_id" />
      </div>
      <template v-if="detail.folder">
        <span />
        <FolderPath :path="detail.folder" :short="detail.library_path" />
      </template>
    </template>
    <template v-if="versions">
      <span class="text-secondary">{{ t('plan.fetch.as') }}</span>
      <div class="fetch-fact">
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
      </div>
    </template>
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
    class="table table-sm small align-middle mb-0 fetch-table"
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
            <template v-if="versions && !side.other">{{ t('plan.fetch.in_library') }}</template>
            <template v-else-if="nameable.length">
              <input
                :id="`fetch-side-${side.other}`"
                class="btn-check"
                type="radio"
                name="fetch-side"
                :checked="isSide(side.other)"
                :disabled="plan.step !== 'review'"
                :data-test="`fetch-names-${side.other ? 'from' : 'own'}`"
                @change="setSide(side.other)"
              />
              <label
                class="name-pick"
                :for="`fetch-side-${side.other}`"
                :title="t('plan.fetch.names_tip')"
                ><i class="bi bi-check-lg" /><span
                  ><span class="d-none d-sm-inline me-2">{{ t('plan.fetch.names_from') }} </span
                  ><ProviderName :id="side.provider" icon /></span
              ></label>
            </template>
            <ProviderName v-else :id="side.provider" icon />
          </th>
        </template>
        <th class="col-fit" />
      </tr>
    </thead>
    <tbody>
      <tr
        v-for="c in detail.found"
        :key="'f' + position(c)"
        :class="{ 'fetch-off': canPick && !sel.has(c) }"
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
              v-else-if="alike(c)"
              class="fw-bold"
              :title="t(canName(c) ? 'plan.fetch.alike' : 'plan.fetch.same')"
              data-test="fetch-alike"
              >{{ canName(c) ? marks.alike : marks.same }}</span
            >
          </td>
          <td
            :class="side.other ? 'at-theirs' : 'at-own'"
            :data-test="side.other ? 'fetch-theirs' : 'fetch-own'"
          >
            <template v-if="canName(c)">
              <input
                :id="`fetch-name-${position(c)}-${side.other}`"
                class="btn-check"
                type="radio"
                :name="`fetch-name-${position(c)}`"
                :checked="isTheirs(c) === side.other"
                :disabled="plan.step !== 'review'"
                @change="setName(c, side.other)"
              />
              <label class="name-pick" :for="`fetch-name-${position(c)}-${side.other}`"
                ><i class="bi bi-check-lg" /><span>{{
                  side.other ? c.from_title : own(c)
                }}</span></label
              >
            </template>
            <span v-else class="name-only">{{ (side.other ? c.from_title : own(c)) || '–' }}</span>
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
          <span class="name-only">{{ c.title || '–' }}</span>
        </td>
        <template v-if="theirs"
          ><td />
          <td
        /></template>
        <td class="at-status text-end">
          <span class="badge text-bg-warning"
            >{{ t('plan.fetch.not_on') }} <ProviderName v-if="from()" :id="from()" /><template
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
          <span class="name-only">{{ c.title || '–' }}</span>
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

<style scoped>
.fetch-facts {
  display: grid;
  grid-template-columns: max-content 1fr;
  column-gap: 0.75rem;
  align-items: baseline;
}
.fetch-fact {
  display: flex;
  flex-wrap: wrap;
  column-gap: 0.5rem;
  align-items: center;
}
/* a name to pick: outlined, the picked one tinted with a check (its room kept, nothing moves) */
.name-pick {
  display: inline-flex;
  gap: 0.25rem;
  cursor: pointer;
  padding: 0.125rem 0.5rem 0.125rem 0.25rem;
  border: 1px solid var(--bs-border-color);
  border-radius: var(--bs-border-radius);
  color: var(--bs-secondary-color);
  font-weight: normal;
}
.name-pick .bi-check-lg {
  visibility: hidden;
}
.name-pick:hover {
  border-color: var(--mg-picked-edge);
}
.btn-check:checked + .name-pick {
  border-color: var(--mg-picked-edge);
  background-color: var(--mg-picked-bg);
  color: var(--bs-emphasis-color);
}
.btn-check:checked + .name-pick .bi-check-lg {
  visibility: visible;
  color: var(--mg-picked-edge);
}
.btn-check:focus-visible + .name-pick {
  outline: 2px solid var(--mg-picked-edge);
  outline-offset: 1px;
}
.btn-check:disabled + .name-pick {
  cursor: default;
}
/* a name with nothing to pick lines up with the ones in boxes */
.name-only {
  display: inline-block;
  padding-left: calc(1.5em + 1px);
}
/* a phone: the other side's name under the first, not beside it */
@media (max-width: 575.98px) {
  .fetch-table tr {
    display: grid;
    grid-template-columns: auto minmax(3rem, max-content) 1fr auto;
    align-items: center;
    border-bottom: 1px solid var(--bs-border-color);
  }
  .fetch-table :is(th, td) {
    border: 0;
  }
  .at-number {
    grid-area: 1 / 2;
  }
  .at-own {
    grid-area: 1 / 3;
  }
  .at-status {
    grid-area: 1 / 4;
  }
  .at-mark {
    grid-area: 2 / 2;
  }
  .at-theirs {
    grid-area: 2 / 3 / 3 / 5;
  }
}
.fetch-off td:not(:first-child) {
  opacity: 0.6;
}
</style>

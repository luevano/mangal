<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import NameTemplate from '@/components/NameTemplate.vue'
import { nameMark, useNamePicks } from '@/composables/names'
import { usePlan } from '@/stores/plan'
import NameCell from './NameCell.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanFacts from './PlanFacts.vue'
import PlanSource from './PlanSource.vue'
import SideHead from './SideHead.vue'
import { base, chapterNumber, type RetitleDetail } from './types'

const { t } = useI18n()

// giving a manga's chapters another provider manga's titles (kind retitle): the library's names
// and the provider's side by side, picked per chapter or a whole side; the plan takes the
// provider's where they say more than the number
interface Row {
  path: string
  chapter: number
  now: string
  theirs: string
  // the plan retitles it (skip: why it can't be)
  retitled?: boolean
  file?: string
  comicInfo?: boolean
  skip?: string
  // theirs is only the number
  number?: boolean
}
const props = defineProps<{ detail: RetitleDetail }>()
const plan = usePlan()
const rows = computed<Row[]>(() => {
  const p = props.detail.plan
  const of = (d: { Path?: string; Chapter: number; ChapterTitle: string }) => ({
    path: d.Path ?? `none-${d.Chapter}`,
    chapter: d.Chapter,
    now: d.ChapterTitle
  })
  return [
    ...(p.Retitles ?? []).map((r) => ({
      ...of(r.Download),
      theirs: r.Title,
      retitled: true,
      file: r.To,
      comicInfo: r.ComicInfo,
      skip: r.Skip
    })),
    ...(p.Kept ?? []).map((k) => ({ ...of(k.Download), theirs: k.Title, number: k.Number })),
    ...(p.Unmatched ?? []).map((d) => ({ ...of(d), theirs: '' }))
  ].sort((a, b) => a.chapter - b.chapter || a.path.localeCompare(b.path))
})
const planned = (r: Row) => !!r.retitled && !r.skip
const canName = (r: Row) => !!plan.spec?.pick && !!r.theirs && r.theirs !== r.now && !r.skip
const { isTheirs, nameable, setName, setSide, isSide, changed } = useNamePicks(rows, {
  key: (r) => r.path,
  can: canName,
  planned,
  plain: (r) => !!r.number
})
const retitled = computed(() => rows.value.filter(isTheirs))
watch(
  () => (changed.value ? retitled.value : undefined),
  (some) => {
    if (plan.spec?.pick) plan.spec.pick.paths = some?.map((r) => r.path)
  }
)
const comicInfo = computed(() => retitled.value.filter((r) => r.comicInfo).length)
const count = (f: (r: Row) => boolean) => rows.value.filter(f).length
const renamed = (r: Row) => isTheirs(r) && !!r.file && r.file !== r.path
const files = ref(false)
</script>

<template>
  <PlanFacts>
    <PlanFact :label="t('plan.retitle.titles_from')">
      <PlanSource :id="detail.from.id" :provider="detail.provider.id" :title="detail.from.title" />
      <span v-if="detail.from.title !== detail.plan.Manga.Title">“{{ detail.from.title }}”</span>
    </PlanFact>
    <PlanFact v-if="comicInfo" :label="t('plan.retitle.also')">{{
      t('plan.retitle.comicinfo', comicInfo)
    }}</PlanFact>
  </PlanFacts>
  <NameTemplate
    class="mb-2"
    setting="download.chapter.name_template"
    :label="t('names.chapters')"
    @leave="plan.close()"
  />
  <div v-if="rows.length" class="d-flex flex-wrap align-items-center gap-2 mb-1">
    <PlanCounts
      class="mb-0 me-auto"
      :parts="[
        t('plan.retitle.retitled', retitled.length),
        t('plan.retitle.stay_n', { n: count((r) => !!r.theirs && !isTheirs(r) && !r.skip) }),
        count((r) => !!r.skip) && t('plan.retitle.skipped_n', { n: count((r) => !!r.skip) }),
        count((r) => !r.theirs) && t('plan.retitle.without_title', { n: count((r) => !r.theirs) })
      ]"
    />
    <div class="form-check form-switch small mb-0">
      <input
        id="retitle-files"
        v-model="files"
        class="form-check-input"
        type="checkbox"
        role="switch"
      />
      <label class="form-check-label" for="retitle-files">{{ t('plan.retitle.files') }}</label>
    </div>
  </div>
  <table v-if="rows.length" class="table table-sm small align-middle mb-0 side-table">
    <thead>
      <tr>
        <th class="col-fit at-number text-end pe-sm-3">#</th>
        <template v-for="other in [false, true]" :key="`${other}`">
          <th v-if="other" class="col-fit at-mark" />
          <th :class="other ? 'at-theirs' : 'at-own'">
            <SideHead
              :provider="other ? detail.provider.id : undefined"
              :pick="!!nameable.length"
              group="retitle-side"
              :checked="isSide(other)"
              :disabled="plan.step !== 'review'"
              :data-test="`retitle-side-${other ? 'theirs' : 'now'}`"
              @pick="setSide(other)"
              ><template v-if="!other" #default>{{ t('plan.retitle.now') }}</template></SideHead
            >
          </th></template
        >
        <th class="col-fit" />
      </tr>
    </thead>
    <tbody>
      <tr v-for="r in rows" :key="r.path" data-test="retitle-row">
        <td class="col-fit at-number text-end pe-sm-3">{{ chapterNumber(r.chapter) }}</td>
        <td class="at-own">
          <NameCell
            :name="r.now"
            :pick="canName(r)"
            :group="`retitle-${r.path}`"
            :checked="!isTheirs(r)"
            :disabled="plan.step !== 'review'"
            @pick="setName(r, false)"
          />
          <div v-if="files && !r.path.startsWith('none-')" class="name-only d-block">
            <FileChip :path="base(r.path)" :gone="renamed(r)" />
          </div>
        </td>
        <td class="col-fit at-mark text-center text-secondary">
          <span
            v-if="nameMark(r.now, r.theirs)"
            class="fw-bold"
            :title="t(nameMark(r.now, r.theirs) === '=' ? 'plan.fetch.same' : 'plan.fetch.alike')"
            >{{ nameMark(r.now, r.theirs) }}</span
          >
        </td>
        <td class="at-theirs">
          <NameCell
            :name="r.theirs"
            :pick="canName(r)"
            :group="`retitle-${r.path}`"
            :checked="isTheirs(r)"
            :disabled="plan.step !== 'review'"
            @pick="setName(r, true)"
          />
          <div v-if="files && renamed(r)" class="name-only d-block">
            <FileChip :path="base(r.file!)" />
          </div>
          <div v-if="r.skip" class="name-only d-block text-warning">
            <i class="bi bi-exclamation-triangle me-1" />{{ r.skip }}
          </div>
        </td>
        <td class="col-fit at-status text-end">
          <span v-if="r.skip" class="badge text-bg-warning">{{ t('plan.retitle.skipped') }}</span>
          <span v-else-if="!r.theirs" class="badge text-bg-warning">{{
            t('plan.retitle.no_title_there')
          }}</span>
          <span v-else-if="isTheirs(r)" class="badge text-bg-success">{{
            t('plan.retitle.new_title')
          }}</span>
          <span v-else class="badge text-bg-light border">{{ t('plan.same') }}</span>
        </td>
      </tr>
    </tbody>
  </table>
</template>

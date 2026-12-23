<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { numberRanges } from '@/composables/leftOut'
import { num, size } from '@/composables/format'
import VolumePreview from '@/components/VolumePreview.vue'
import BeforeAfter from './BeforeAfter.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { LayoutDetail } from './types'

const { t } = useI18n()

// a volume layout (kind layout): each volume with what happens to it and its file, its
// chapters' moves inside; the chapters in no volume last. Several mangas: a head each
const props = defineProps<{ detail: LayoutDetail }>()
type Manga = LayoutDetail['mangas'][number]
type Volume = Manga['volumes'][number]
const BADGE: Record<string, string> = {
  builds: 'text-bg-success',
  rebuilds: 'text-bg-info',
  opens: 'text-bg-warning',
  moves: 'text-bg-info',
  waits: 'text-bg-light border',
  cant: 'text-bg-danger',
  stays: 'text-bg-light border'
}
const count = (action: string) =>
  props.detail.mangas.reduce((n, m) => n + m.volumes.filter((v) => v.action === action).length, 0)
const moves = computed(() =>
  props.detail.mangas.reduce(
    (n, m) => n + m.moves.filter((x) => x.how === 'move' || x.how === 'take_out').length,
    0
  )
)
const movesOf = (m: Manga, v: Volume) => m.moves.filter((x) => v.number === (x.volume ?? 0))
const previewing = ref<{ manga: Manga; volume: Volume }>()
// a chapter joined in a file isn't one that moves
const joined = (v: Volume) => v.action === 'builds' || v.action === 'rebuilds'
const loose = (m: Manga) => m.moves.filter((x) => !x.volume)
</script>

<template>
  <PlanCounts
    :parts="[
      count('builds') + count('rebuilds') &&
        t('plan.layout.files_n', count('builds') + count('rebuilds')),
      count('opens') && t('plan.layout.opened_n', count('opens')),
      moves && t('plan.layout.moves_n', moves),
      count('waits') && t('plan.layout.waiting_n', count('waits')),
      detail.adds && t('plan.layout.adds', { size: size(detail.adds) }),
      detail.trash && t('plan.layout.trash', { size: size(detail.trash) })
    ]"
  />
  <PlanRows>
    <template v-for="m in detail.mangas" :key="m.manga">
      <PlanRow v-if="detail.mangas.length > 1" :manga="m.manga" :title="m.title">
        <template #badges
          ><span class="badge text-bg-secondary">{{
            t(`volumes.layout.kind.${m.layout.kind}`)
          }}</span></template
        >
      </PlanRow>
      <li v-if="m.one_volume" class="list-group-item px-2 py-1 text-secondary">
        {{ t('plan.layout.one_volume') }}
      </li>
      <PlanRow
        v-for="v in m.volumes"
        :key="v.number"
        :expandable="!!(movesOf(m, v).length || v.file || v.cover || v.missing?.length || v.why)"
        :title="t('volumes.volume', { n: num(v.number) }) + (v.title ? `: ${v.title}` : '')"
        data-test="layout-volume"
      >
        <template v-if="joined(v) && v.file" #title
          >{{ t('volumes.volume', { n: num(v.number) })
          }}<template v-if="v.title">: {{ v.title }}</template>
          <span class="d-block small text-secondary" data-test="layout-into">{{
            t(`plan.layout.into.${movesOf(m, v).some((x) => x.how === 'pack') ? 'pack' : 'keep'}`, {
              chapters: numberRanges(v.chapters),
              file: v.file
            })
          }}</span></template
        >
        <template #badges>
          <span class="badge text-bg-light border">{{
            t('volumes.chapters', { chapters: numberRanges(v.chapters) })
          }}</span>
          <span v-if="v.covers" class="badge text-bg-light border">{{
            t('plan.layout.covers_inside', v.covers)
          }}</span>
          <span v-if="v.manual" class="badge text-bg-light border">{{
            t('volumes.make.by_hand')
          }}</span>
          <span v-if="v.removed" class="badge text-bg-warning">{{
            t('plan.layout.removed', v.removed)
          }}</span>
          <span v-if="v.added" class="badge text-bg-success">{{
            t('plan.layout.added', v.added)
          }}</span>
          <span v-for="s in v.steps" :key="s" class="badge text-bg-secondary">{{ s }}</span>
          <span class="badge" :class="BADGE[v.action]" data-test="layout-action">{{
            t(`plan.layout.action.${v.action}`)
          }}</span>
        </template>
        <div v-if="v.why" class="text-danger">{{ v.why }}</div>
        <div v-if="v.missing?.length" class="text-warning-emphasis">
          <i class="bi bi-exclamation-triangle me-1" />{{
            t('volumes.missing', { chapters: numberRanges(v.missing) })
          }}
        </div>
        <div v-else-if="v.action === 'waits'" class="text-secondary">
          {{ t('plan.layout.waits_last') }}
        </div>
        <button
          v-if="v.book && !v.manual"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0 my-1"
          :title="t('volumes.preview.tip')"
          data-test="layout-preview"
          @click="previewing = { manga: m, volume: v }"
        >
          <i class="bi bi-eye me-1" />{{ t('volumes.preview.button') }}
        </button>
        <div v-if="v.file"><BeforeAfter files :to="v.file" /></div>
        <div v-if="v.cover"><BeforeAfter files :to="v.cover" /></div>
        <div v-for="x in movesOf(m, v)" :key="x.from" data-test="layout-move">
          <BeforeAfter files :from="x.from" :to="x.to" />
          <span v-if="x.how !== 'move'" class="text-secondary ms-1">{{
            t(`plan.layout.how.${x.how}`)
          }}</span>
        </div>
      </PlanRow>
      <PlanRow
        v-if="loose(m).length"
        expandable
        :title="t('volumes.loose')"
        data-test="layout-loose"
      >
        <template #badges
          ><span class="badge text-bg-info">{{ t('plan.layout.action.moves') }}</span></template
        >
        <div v-for="x in loose(m)" :key="x.from">
          <BeforeAfter files :from="x.from" :to="x.to" />
        </div>
      </PlanRow>
    </template>
  </PlanRows>
  <VolumePreview
    v-if="previewing"
    open
    :manga="previewing.manga.manga"
    :title="
      t('volumes.preview.title', {
        n: num(previewing.volume.number),
        title: previewing.manga.title
      })
    "
    :book="previewing.volume.book"
    @close="previewing = undefined"
  />
</template>

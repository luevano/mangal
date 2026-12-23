<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import BeforeAfter from './BeforeAfter.vue'
import MemoryLine from './MemoryLine.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, chapterNumber, type RepackDetail } from './types'

const { t } = useI18n()

type Chapter = RepackDetail['chapters'][number]

// a repack (kind repack): per chapter its steps as badges, pages and format before → after,
// whether the new version becomes the chapter's file, and where the one it has goes
const props = defineProps<{ detail: RepackDetail }>()
const todo = computed(() => props.detail.chapters.filter((c) => !c.nothing))
const pages = (list: number[]) =>
  list.length === 1
    ? t('plan.repack.page', { n: list[0] })
    : t('plan.repack.pages', { n: list.length }, list.length)
const steps = (c: Chapter) => {
  const out: string[] = []
  if (c.removed?.length) out.push(t('plan.repack.removes', { pages: pages(c.removed) }))
  if (c.inserted?.length)
    out.push(t('plan.repack.adds', { n: c.inserted.length }, c.inserted.length))
  if (c.upscale && props.detail.upscale)
    out.push(t('plan.repack.upscale', { scale: props.detail.upscale.scale ?? 2 }))
  if (c.spreads) {
    const dir = c.right_to_left ? 'rtl' : 'ltr'
    out.push(
      t(
        props.detail.split_mode === 'fold'
          ? `plan.repack.splits_${dir}_fold`
          : `plan.repack.splits_${dir}`,
        c.spreads
      )
    )
  }
  if (c.webp) out.push(t('plan.repack.webp', { quality: props.detail.quality || 90 }))
  if (c.to !== c.format) out.push(t('plan.repack.as', { format: c.to }))
  return out
}
const original = computed(() =>
  props.detail.inactive
    ? ''
    : props.detail.keep_original
      ? t('plan.repack.kept_in_versions')
      : t('plan.repack.to_trash')
)
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.repack.repacked', todo.length),
      detail.chapters.length > todo.length &&
        t('plan.repack.unchanged_n', { n: detail.chapters.length - todo.length }),
      detail.inactive
        ? t('plan.repack.kept_aside')
        : t('plan.repack.originals', { where: original }),
      detail.preview && t('plan.repack.preview_first')
    ]"
  />
  <MemoryLine v-if="detail.memory" :memory="detail.memory" />
  <PlanRows>
    <PlanRow
      v-for="c in detail.chapters"
      :key="c.path"
      expandable
      :title="t('plan.chapter', { n: chapterNumber(c.chapter) })"
      data-test="repack-row"
    >
      <template #badges>
        <span v-for="s in steps(c)" :key="s" class="badge text-bg-info" data-test="repack-step">{{
          s
        }}</span>
        <span v-if="c.nothing" class="badge text-bg-light border">{{
          t('plan.repack.unchanged')
        }}</span>
        <span v-else class="badge text-bg-light border">{{
          t('plan.repack.pages_change', { from: c.pages, to: c.pages_after })
        }}</span>
        <span
          v-if="!c.nothing"
          class="badge"
          :class="detail.inactive ? 'text-bg-light border' : 'text-bg-success'"
          >{{ detail.inactive ? t('plan.repack.inactive') : t('plan.repack.active') }}</span
        >
        <span
          v-if="c.no_pages && !c.nothing"
          class="badge text-bg-warning"
          data-test="repack-read-only"
          >{{ t('plan.repack.read_only') }}</span
        >
        <span v-if="c.stream" class="badge text-bg-warning" data-test="repack-streamed">{{
          t('plan.repack.streamed')
        }}</span>
      </template>
      <div v-if="c.nothing" class="text-secondary">{{ t('plan.repack.nothing_to_do') }}</div>
      <template v-else>
        <div>
          <BeforeAfter
            files
            :from="base(c.path)"
            :to="c.target ? base(c.target) : undefined"
            :none="t('plan.repack.kept_in_versions')"
          />
        </div>
        <div class="text-secondary">
          {{ c.format }} <i class="bi bi-arrow-right" /> {{ c.to
          }}<template v-if="!detail.inactive">
            · {{ t('plan.repack.original', { where: original }) }}</template
          >
        </div>
        <div v-if="c.direction_unknown" class="text-warning">
          <i class="bi bi-exclamation-triangle me-1" />{{ t('plan.repack.direction_unknown') }}
        </div>
        <div v-if="c.no_pages" class="text-warning">
          <i class="bi bi-exclamation-triangle me-1" />{{
            t('plan.repack.no_pages', { format: c.to })
          }}
        </div>
        <div v-if="c.no_comic_info" class="text-warning">
          <i class="bi bi-exclamation-triangle me-1" />{{
            t('plan.repack.no_comic_info', { format: c.to })
          }}
        </div>
      </template>
    </PlanRow>
  </PlanRows>
  <div
    v-if="detail.keep_original && !detail.inactive && todo.length"
    class="small text-warning"
    data-test="repack-plan-disk"
  >
    <i class="bi bi-exclamation-triangle me-1" />{{ t('plan.repack.disk') }}
  </div>
  <div v-else-if="!detail.inactive && todo.length" class="small text-secondary">
    {{ t('plan.repack.undo_brings_back') }}
  </div>
</template>

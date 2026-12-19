<script setup lang="ts">
import CoverImg from '@/components/CoverImg.vue'
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { richText } from '@/composables/richText'

// a manga's page header, the same on every manga page: the cover, the title with the
// page's actions to its right, a line under it (subtitle), the badges, then the
// description with the genres and tags, and beside them (~30%) the default slot (tracking)
const props = defineProps<{
  title: string
  cover?: string
  description?: string
  genres?: string[]
  tags?: string[]
}>()

// the description fills the height beside the tracking (at least 3 lines), the genres and
// tags one row under it: each has its own "more" when that cuts something
const { t } = useI18n()
const openDesc = ref(false)
const openTags = ref(false)
const open = computed(() => openDesc.value || openTags.value)
// opening the tags keeps the description at the height it had
const keptHeight = ref(0)
function toggleTags() {
  if (!openTags.value && !openDesc.value) keptHeight.value = clip.value?.clientHeight ?? 0
  openTags.value = !openTags.value
}

const main = useTemplateRef<HTMLElement>('main')
const clip = useTemplateRef<HTMLElement>('clip')
const descBody = useTemplateRef<HTMLElement>('descBody')
const tagRow = useTemplateRef<HTMLElement>('tagRow')
const measurer = useTemplateRef<HTMLElement>('measurer')
const cut = ref(false)
const all = computed(() => [
  ...(props.genres ?? []).map((t) => ({ t, genre: true })),
  ...(props.tags ?? []).map((t) => ({ t, genre: false }))
])
const fit = ref(Infinity)

function measure() {
  const el = clip.value,
    box = main.value,
    text = descBody.value
  if (el && box && text && !open.value) {
    if (getComputedStyle(box).contain.includes('size')) {
      // beside the tracking: cut only when the text doesn't fit in the whole space (the
      // "more" button's room included, or "more" would show for half a line)
      const tags = tagRow.value
        ? tagRow.value.offsetHeight + parseFloat(getComputedStyle(tagRow.value).marginTop)
        : 0
      cut.value = text.offsetHeight > box.clientHeight - tags + 1
    } else cut.value = el.scrollHeight > el.clientHeight + 1
  }
  // how many pills fit on one row, with the "+N more" pill after them
  const row = tagRow.value,
    m = measurer.value
  if (!row || !m) return
  const pills = [...m.children] as HTMLElement[]
  const more = pills.pop()!
  const gap = 4
  const width = row.clientWidth
  let used = 0,
    n = 0
  for (const p of pills) {
    const w = p.offsetWidth + (n ? gap : 0)
    if (used + w > width) break
    used += w
    n++
  }
  if (n < pills.length)
    while (n > 0 && used + gap + more.offsetWidth > width)
      used -= pills[--n]!.offsetWidth + (n ? gap : 0)
  fit.value = n
}
const shown = computed(() =>
  openTags.value || fit.value >= all.value.length ? all.value : all.value.slice(0, fit.value)
)

const resize = new ResizeObserver(measure)
watch([main, clip, descBody, tagRow], (els, old) => {
  for (const el of old ?? []) if (el) resize.unobserve(el)
  for (const el of els) if (el) resize.observe(el)
})
watch(all, () => requestAnimationFrame(measure))
onBeforeUnmount(() => resize.disconnect())
</script>

<template>
  <div class="manga-head d-flex gap-3 mb-3" data-test="manga-header">
    <div class="manga-cover flex-shrink-0">
      <CoverImg size="large" :src="cover" />
    </div>
    <div class="manga-side flex-grow-1 min-w-0">
      <div class="manga-titlerow d-flex flex-wrap align-items-start gap-2">
        <h4 class="mb-0 me-auto text-break" data-test="manga-title">{{ title }}</h4>
        <div class="d-flex flex-wrap gap-2 justify-content-end" data-test="manga-actions">
          <slot name="actions" />
        </div>
      </div>
      <div v-if="$slots.subtitle" class="manga-sub small text-secondary mt-1">
        <slot name="subtitle" />
      </div>
      <div
        v-if="$slots.badges"
        class="manga-badges d-flex flex-wrap align-items-center gap-1 mt-2"
        data-test="manga-badges"
      >
        <slot name="badges" />
      </div>
      <div class="manga-body mt-2" :class="{ 'with-side': $slots.default, open }">
        <div
          v-if="description || all.length || $slots.default"
          ref="main"
          class="manga-main min-w-0"
        >
          <template v-if="description">
            <div
              ref="clip"
              class="manga-clip"
              :class="{ faded: cut && !openDesc, full: openDesc }"
              :style="
                openTags && !openDesc && keptHeight
                  ? { height: `${keptHeight}px`, flex: 'none' }
                  : undefined
              "
            >
              <!-- eslint-disable-next-line vue/no-v-html -- sanitized by richText -->
              <div
                ref="descBody"
                class="manga-description"
                data-test="manga-description"
                v-html="richText(description)"
              />
            </div>
            <button
              v-if="cut || openDesc"
              type="button"
              class="btn btn-link btn-sm p-0 align-self-start"
              data-test="description-more"
              @click="openDesc = !openDesc"
            >
              {{ openDesc ? t('manga.less') : t('manga.more') }}
            </button>
          </template>
          <div
            v-if="all.length"
            ref="tagRow"
            class="d-flex flex-wrap gap-1 mt-2 w-100"
            data-test="manga-tags"
          >
            <span
              v-for="p in shown"
              :key="p.t + p.genre"
              class="badge rounded-pill"
              :class="p.genre ? 'tag-genre' : 'tag'"
              >{{ p.t }}</span
            >
            <button
              v-if="openTags || shown.length < all.length"
              type="button"
              class="badge rounded-pill tag-more"
              data-test="tags-more"
              @click="toggleTags"
            >
              {{
                openTags ? t('manga.less') : t('manga.tags_more', { n: all.length - shown.length })
              }}
            </button>
          </div>
          <!-- off screen: every pill's width, for the row's fit -->
          <div ref="measurer" class="tag-measurer d-flex gap-1" aria-hidden="true">
            <span
              v-for="p in all"
              :key="p.t + p.genre"
              class="badge rounded-pill"
              :class="p.genre ? 'tag-genre' : 'tag'"
              >{{ p.t }}</span
            >
            <span class="badge rounded-pill tag-more">{{
              t('manga.tags_more', { n: all.length })
            }}</span>
          </div>
        </div>
        <div v-if="$slots.default" class="min-w-0"><slot /></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.manga-cover {
  width: clamp(96px, 16vw, 200px);
}
/* the header's text column as tall as the cover at least: the description fills it */
.manga-side {
  display: flex;
  flex-direction: column;
}
.manga-body {
  flex: 1 1 auto;
  display: grid;
  gap: 1rem;
}
.manga-main {
  display: flex;
  flex-direction: column;
  position: relative;
}
.manga-clip {
  max-height: 12em;
  overflow: hidden;
}
.manga-clip.full {
  max-height: none;
}
.manga-clip.faded {
  mask-image: linear-gradient(to bottom, black calc(100% - 2em), transparent);
}
.manga-description :deep(p) {
  margin-bottom: 0.5em;
}
.manga-description :deep(:is(h1, h2, h3, h4, h5, h6)) {
  font-size: 1em;
  font-weight: bold;
  margin: 0.5em 0 0.25em;
}
.tag-measurer {
  position: absolute;
  visibility: hidden;
  pointer-events: none;
  left: 0;
  top: 0;
  width: 0;
  overflow: hidden;
}
.tag-measurer > * {
  flex-shrink: 0;
}
/* phones: the title, its line and badges beside the cover, the description and tracking
   the whole width under it */
@media (max-width: 575.98px) {
  .manga-head {
    display: grid !important;
    grid-template-columns: 96px minmax(0, 1fr);
    grid-template-rows: auto auto 1fr auto;
    column-gap: 1rem;
  }
  .manga-side {
    display: contents;
  }
  .manga-cover {
    grid-area: 1 / 1 / 4 / 2;
    align-self: start;
    width: 96px;
  }
  .manga-titlerow {
    grid-area: 1 / 2;
  }
  .manga-sub {
    grid-area: 2 / 2;
  }
  .manga-badges {
    grid-area: 3 / 2;
    align-self: start;
  }
  .manga-body {
    grid-area: 4 / 1 / 5 / 3;
  }
  .manga-titlerow > [data-test='manga-actions'] {
    justify-content: flex-start !important;
  }
}
@media (min-width: 992px) {
  .manga-body.with-side {
    grid-template-columns: 7fr 3fr;
  }
  /* beside the tracking: as tall as it is (contain: its own height doesn't count) */
  .manga-body.with-side:not(.open) .manga-main {
    contain: size;
    min-height: 9em;
  }
  .manga-body.with-side:not(.open) .manga-clip {
    flex: 1 1 auto;
    min-height: 4.5em;
    max-height: none;
  }
}
</style>

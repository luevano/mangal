<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { coverURL } from '@/api/urls'
import type { LibrarySource } from '@/api/schemas'
import CoverImg from '@/components/CoverImg.vue'
import MangaChip from '@/components/MangaChip.vue'
import PickBox from '@/components/PickBox.vue'
import SourceBadge from '@/components/SourceBadge.vue'

// pick one library manga of a list (merge's other one, or the one that stays): cover, title,
// its reference, chapters, providers and folder, the suggested one marked; side: what goes at
// the right of each (a merge button); whole: as long as it is, no scrolling inside
const model = defineModel<number | undefined>()
const { t } = useI18n()
const group = useId()
interface Choice {
  id: number
  title: string
  slug?: string
  chapters?: number
  path?: string
  sources?: LibrarySource[]
  // more about it (watched)
  note?: string
}
defineSlots<{ side?(p: { manga: Choice }): unknown }>()
defineProps<{
  mangas: Choice[]
  suggested?: number
  whole?: boolean
}>()
// its provider folder and name, the whole path on hover
const short = (path: string) => path.split(/[/\\]/).slice(-2).join('/')
</script>

<template>
  <div :class="['choice-list', { whole }]" data-test="manga-choices">
    <div v-for="m in mangas" :key="m.id" class="choice" data-test="manga-choice">
      <PickBox
        block
        :group="group"
        :checked="model === m.id"
        :value="m.id"
        :data-test="`manga-choice-${m.id}`"
        @pick="model = m.id"
      >
        <span class="d-flex gap-2 align-items-center">
          <CoverImg size="thumb" :src="coverURL(m.id)" />
          <span class="min-w-0">
            {{ m.title
            }}<span v-if="m.id === suggested" class="badge text-bg-info ms-1">{{
              t('library.choices.suggested')
            }}</span>
            <span class="d-flex flex-wrap column-gap-2 align-items-center small text-secondary"
              ><MangaChip :id="m.id" :slug="m.slug ?? ''" :title="m.title" />
              <span v-if="m.chapters !== undefined">{{
                t('library.choices.chapters', m.chapters)
              }}</span>
              <SourceBadge v-for="s in m.sources" :key="s.provider + s.manga_id" :source="s" />
              <span v-if="m.note">{{ m.note }}</span>
              <span v-if="m.path" class="text-break" :title="m.path">{{
                short(m.path)
              }}</span></span
            >
          </span>
        </span>
      </PickBox>
      <slot name="side" :manga="m" />
    </div>
  </div>
</template>

<style scoped>
.choice-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 0.375rem;
  max-height: 45vh;
  overflow: auto;
}
.choice-list.whole {
  max-height: none;
}
.choice {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.choice :deep(.pick-block) {
  flex: 1 1 0;
  min-width: 0;
}
/* a phone: what's at the side goes under the box */
@media (max-width: 575.98px) {
  .choice {
    flex-wrap: wrap;
    justify-content: end;
  }
  .choice :deep(.pick-block) {
    flex-basis: 100%;
  }
}
</style>

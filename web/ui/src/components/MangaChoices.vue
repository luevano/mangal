<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import MangaChip from '@/components/MangaChip.vue'
import PickBox from '@/components/PickBox.vue'

// pick one library manga of a list (merge's other one, or the one that stays): cover, title,
// its reference, chapters and folder, the suggested one marked
const model = defineModel<number | undefined>()
const { t } = useI18n()
const group = useId()
defineProps<{
  mangas: { id: number; title: string; slug?: string; chapters: number; path?: string }[]
  suggested?: number
}>()
// its provider folder and name, the whole path on hover
const short = (path: string) => path.split(/[/\\]/).slice(-2).join('/')
</script>

<template>
  <div class="choice-list" data-test="manga-choices">
    <div v-for="m in mangas" :key="m.id">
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
              <span>{{ t('library.choices.chapters', m.chapters) }}</span>
              <span v-if="m.path" class="text-break" :title="m.path">{{
                short(m.path)
              }}</span></span
            >
          </span>
        </span>
      </PickBox>
    </div>
  </div>
</template>

<style scoped>
.choice-list {
  display: grid;
  gap: 0.375rem;
  max-height: 45vh;
  overflow: auto;
}
</style>

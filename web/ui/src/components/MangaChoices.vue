<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MangaChip from '@/components/MangaChip.vue'

// pick one library manga of a list (merge's other one, or the one that stays): title, its reference,
// chapters and folder, the suggested one marked
const model = defineModel<number | undefined>()
const { t } = useI18n()
defineProps<{
  mangas: { id: number; title: string; slug?: string; chapters: number; path?: string }[]
  suggested?: number
}>()
</script>

<template>
  <div class="list-group choice-list" data-test="manga-choices">
    <label
      v-for="m in mangas"
      :key="m.id"
      class="list-group-item list-group-item-action d-flex gap-2"
    >
      <input v-model="model" class="form-check-input flex-shrink-0" type="radio" :value="m.id" />
      <span class="min-w-0">
        {{ m.title
        }}<span v-if="m.id === suggested" class="badge text-bg-info ms-1">{{
          t('library.choices.suggested')
        }}</span>
        <span class="d-flex gap-1 align-items-center small text-secondary text-truncate"
          ><MangaChip :id="m.id" :slug="m.slug ?? ''" :title="m.title" /> ·
          {{ t('library.choices.chapters', m.chapters)
          }}<template v-if="m.path"> · {{ m.path }}</template></span
        >
      </span>
    </label>
  </div>
</template>

<style scoped>
.choice-list {
  max-height: 40vh;
  overflow: auto;
}
</style>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Duplicate } from '@/api/schemas'
import MangaChoices from '@/components/MangaChoices.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import MergeButton from '@/components/MergeButton.vue'

// library mangas sharing a metadata id (the duplicates page, health's finding of them): pick
// the one that stays (the suggested one first), merge one or all of the others into it
const props = defineProps<{ group: Duplicate }>()
const { t } = useI18n()
const picked = ref<number>()
const keep = computed(
  () => props.group.mangas.find((m) => m.id === picked.value) ?? props.group.mangas[0]!
)
const others = computed(() => props.group.mangas.filter((m) => m !== keep.value))
</script>

<template>
  <div data-test="duplicate-group">
    <div class="d-flex align-items-center gap-2 mb-2 small">
      {{ t('duplicates.sharing') }} <MetaIDBadge :source="group.source" :id="group.id" />
      <MergeButton v-if="others.length > 1" class="ms-auto" all :keep="keep" :others="others" />
    </div>
    <MangaChoices
      whole
      :model-value="keep.id"
      :mangas="group.mangas"
      :suggested="group.mangas[0]?.id"
      data-test="duplicate-mangas"
      @update:model-value="(id) => (picked = id)"
    >
      <template #side="{ manga }">
        <span class="duplicate-side">
          <MergeButton v-if="manga.id !== keep.id" :keep="keep" :others="[manga]" />
          <span v-else class="badge text-bg-success">{{ t('duplicates.stays') }}</span>
        </span>
      </template>
    </MangaChoices>
  </div>
</template>

<style scoped>
/* the same width with a button or the badge: the boxes line up */
.duplicate-side {
  flex: 0 0 9rem;
  text-align: right;
}
@media (max-width: 575.98px) {
  .duplicate-side {
    flex-basis: auto;
  }
}
</style>

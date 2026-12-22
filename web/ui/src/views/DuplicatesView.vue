<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { Duplicate } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import MangaChoices from '@/components/MangaChoices.vue'

const { t } = useI18n()

crumbs(() => [
  { title: t('library.crumb'), to: { name: 'library' } },
  { title: t('duplicates.crumb') }
])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/duplicates')),
  [() => changes.version]
)
const pager = usePager(data, 50)

// the one that stays of each group: the suggested one, or the one picked while it's there
const kept = reactive<Record<string, number>>({})
const keep = (d: Duplicate) =>
  (d.mangas.find((m) => m.id === kept[d.source + d.id]) ?? d.mangas[0])!.id

function merge(d: Duplicate, keep: number, other: number) {
  const k = d.mangas.find((m) => m.id === keep)
  const o = d.mangas.find((m) => m.id === other)
  plan.open({
    title: t('duplicates.merge_title', { other: o?.title, keep: k?.title }),
    verb: t('plan.verb.merge'),
    run: change('POST', '/library/merge', { keep, other })
  })
}
</script>

<template>
  <p class="small text-secondary">{{ t('duplicates.intro') }}</p>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.length"
    :empty-text="t('duplicates.none')"
  />
  <div
    v-for="d in pager.items.value"
    :key="d.source + d.id"
    class="card mb-2"
    data-test="duplicate"
  >
    <div class="card-header small d-flex align-items-center gap-2">
      {{ t('duplicates.sharing') }} <MetaIDBadge :source="d.source" :id="d.id" />
    </div>
    <MangaChoices
      whole
      class="p-2"
      :model-value="keep(d)"
      :mangas="d.mangas"
      :suggested="d.mangas[0]?.id"
      @update:model-value="(id) => (kept[d.source + d.id] = id!)"
    >
      <template #side="{ manga }">
        <span class="duplicate-side">
          <button
            v-if="manga.id !== keep(d) && st.allows('POST /v1/library/merge')"
            class="opens btn btn-sm btn-outline-primary"
            data-test="merge-into"
            @click="merge(d, keep(d), manga.id)"
          >
            {{ t('duplicates.merge') }}
          </button>
          <span v-else-if="manga.id === keep(d)" class="badge text-bg-success">{{
            t('duplicates.stays')
          }}</span>
        </span>
      </template>
    </MangaChoices>
  </div>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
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

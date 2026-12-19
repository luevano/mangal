<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import GoToCard from '@/components/GoToCard.vue'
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
import SourceBadge from '@/components/SourceBadge.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import MangaChip from '@/components/MangaChip.vue'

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
    <ul class="list-group list-group-flush">
      <li v-for="(m, i) in d.mangas" :key="m.id" class="list-group-item px-2 py-1">
        <GoToCard
          flat
          :title="m.title"
          :to="{ name: 'library-manga', params: { id: m.id, slug: m.slug || undefined } }"
          data-test="duplicate-manga"
        >
          <template #title>
            <span class="badge me-2" :class="i === 0 ? 'text-bg-success' : 'text-bg-secondary'">{{
              i === 0 ? t('duplicates.keep') : t('duplicates.other_one')
            }}</span
            >{{ m.title }}
          </template>
          <template #side>
            <MangaChip :id="m.id" :slug="m.slug" :title="m.title" class="small" />
            <span class="small text-secondary">{{
              t('duplicates.chapters', { n: m.chapters })
            }}</span>
            <SourceBadge
              v-for="s in m.sources"
              :key="s.provider + s.manga_id"
              :source="s"
              :star="s.current && m.sources.length > 1"
              :manga="m.id"
            />
            <button
              v-if="i > 0 && st.allows('POST /v1/library/merge')"
              class="opens btn btn-sm btn-outline-primary py-0"
              data-test="merge-into-first"
              @click="merge(d, d.mangas[0]!.id, m.id)"
            >
              {{ t('duplicates.merge_first') }}
            </button>
            <button
              v-if="i > 0 && st.allows('POST /v1/library/merge')"
              class="opens btn btn-sm btn-outline-secondary py-0"
              @click="merge(d, m.id, d.mangas[0]!.id)"
            >
              {{ t('duplicates.keep_this') }}
            </button>
          </template>
        </GoToCard>
      </li>
    </ul>
  </div>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>

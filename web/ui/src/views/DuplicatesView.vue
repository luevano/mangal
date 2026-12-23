<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import DuplicateGroup from '@/components/DuplicateGroup.vue'

const { t } = useI18n()

crumbs(() => [
  { title: t('library.crumb'), to: { name: 'library' } },
  { title: t('duplicates.crumb') }
])
const changes = useChanges()
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/duplicates')),
  [() => changes.version]
)
const pager = usePager(data, 50)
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
    <div class="card-body p-2">
      <DuplicateGroup :group="d" />
    </div>
  </div>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>

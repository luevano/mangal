<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive } from 'vue'
import GoToCard from '@/components/GoToCard.vue'
import FileChip from '@/components/FileChip.vue'
import BeforeAfter from '@/components/plan/BeforeAfter.vue'
import { base } from '@/components/plan/types'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { MangaUpgrade } from '@/api/schemas'
import CrumbActions from '@/components/CrumbActions.vue'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { chaptersLabel } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'
import { useToasts } from '@/stores/toasts'
import ProviderName from '@/components/ProviderName.vue'

const { t } = useI18n()

// the TUI's and `mangal library upgrade`'s levels: the summary, a manga's ranges, its chapters
crumbs(() => [
  { title: t('upgrade.library'), to: { name: 'library' } },
  { title: t('upgrade.title') }
])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const toasts = useToasts()
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/upgrade')),
  [() => changes.version]
)
const pager = usePager(
  computed(() => data.value?.mangas),
  50
)
// the chapters without a source id by site: their site tells each one's manga (library ids)
const { data: ids } = useLoad(() => ok(client.GET('/v1/library/ids')), [() => changes.version])

// open are the mangas expanded: their plan with the chapters once loaded, and whether
// the chapters are shown
const open = reactive(
  new Map<number, { manga?: MangaUpgrade; chapters: boolean; error?: string }>()
)

async function toggle(id: number) {
  if (open.has(id)) {
    open.delete(id)
    return
  }
  open.set(id, { chapters: false })
  try {
    const p = await ok(client.GET('/v1/library/mangas/{id}/upgrade', { params: { path: { id } } }))
    open.set(id, { manga: p.mangas[0], chapters: false })
  } catch (e) {
    open.set(id, { chapters: false, error: String(e) })
  }
}

function upgrade(m?: MangaUpgrade) {
  plan.open({
    title: m ? t('upgrade.plan_one', { title: m.title }) : t('upgrade.plan_all'),
    verb: t('plan.verb.upgrade'),
    run: change('POST', '/library/upgrade', m ? { manga: m.id } : {})
  })
}

function lookUp(provider?: string) {
  plan.open({
    title: provider ? t('upgrade.look_up_one', { provider }) : t('upgrade.look_up_all'),
    verb: t('plan.verb.look_up'),
    run: change('POST', '/library/ids', provider ? { providers: [provider] } : {})
  })
}

// why a site's chapters can't be looked up (cant_look_up)
function cantLookUp(why: string): string {
  if (why === 'not_installed') return t('upgrade.cant.not_installed')
  if (why === 'unsupported') return t('upgrade.cant.unsupported')
  return t('upgrade.cant.why', { why })
}

async function exportJSON() {
  try {
    const all = await ok(
      client.GET('/v1/library/upgrade', { params: { query: { chapters: true } } })
    )
    const a = document.createElement('a')
    a.href = URL.createObjectURL(
      new Blob([JSON.stringify(all, null, 2)], { type: 'application/json' })
    )
    a.download = 'mangal-upgrade.json'
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    toasts.push('danger', t('upgrade.export_failed', { error: String(e) }))
  }
}
</script>

<template>
  <CrumbActions>
    <button class="btn btn-sm btn-outline-secondary" data-test="export" @click="exportJSON">
      {{ t('upgrade.export') }}
    </button>
    <button
      v-if="st.allows('POST /v1/library/upgrade') && data?.kinds.length"
      class="opens btn btn-sm btn-outline-primary"
      data-test="upgrade-all"
      @click="upgrade()"
    >
      {{ t('upgrade.upgrade_all') }}
    </button>
  </CrumbActions>
  <p class="small text-secondary">{{ t('upgrade.intro', { schema: data?.schema ?? '' }) }}</p>
  <LoadState :loading="loading && !data" :error="error" />
  <template v-if="data">
    <PlanRows data-test="upgrade-kinds">
      <PlanRow v-for="k in data.kinds" :key="k.kind" :title="k.what">
        <template #badges
          ><span class="badge text-bg-info">{{
            t('upgrade.kind_count', { chapters: k.chapters, mangas: k.mangas })
          }}</span></template
        >
      </PlanRow>
      <PlanRow v-if="data.unfillable" :title="t('upgrade.unfillable')">
        <template #badges
          ><span class="badge text-bg-warning">{{
            t('upgrade.unfillable_count', { n: data.unfillable }, data.unfillable)
          }}</span></template
        >
      </PlanRow>
      <PlanRow :title="t('upgrade.nothing')">
        <template #badges
          ><span class="badge text-bg-light border">{{
            t('upgrade.up_to_date', { n: data.up_to_date })
          }}</span></template
        >
      </PlanRow>
    </PlanRows>
    <div v-if="ids?.providers.length" class="mb-3" data-test="ids">
      <div class="d-flex flex-wrap gap-2 align-items-center">
        <span class="small me-auto">{{ t('upgrade.ids_intro') }}</span>
        <button
          v-if="ids.providers.some((p) => !p.cant_look_up) && st.allows('POST /v1/library/ids')"
          class="opens btn btn-sm btn-outline-primary py-0"
          data-test="ids-all"
          @click="lookUp()"
        >
          {{ t('upgrade.look_up_all_ids') }}
        </button>
      </div>
      <table class="table table-sm small mb-0">
        <thead>
          <tr>
            <th>{{ t('upgrade.column.site') }}</th>
            <th>{{ t('upgrade.column.chapters') }}</th>
            <th>{{ t('upgrade.column.mangas') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in ids.providers" :key="p.provider" data-test="ids-provider">
            <td><ProviderName :id="p.provider" /></td>
            <td>{{ p.chapters }}</td>
            <td>{{ p.mangas }}</td>
            <td class="text-end">
              <span v-if="p.cant_look_up" class="text-body-secondary" data-test="ids-cant">{{
                cantLookUp(p.cant_look_up)
              }}</span>
              <button
                v-else-if="st.allows('POST /v1/library/ids')"
                class="opens btn btn-sm btn-outline-primary py-0"
                data-test="ids-one"
                @click="lookUp(p.provider)"
              >
                {{ t('upgrade.look_up_ids') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ul v-if="pager.items.value.length" class="list-group mb-2">
      <li
        v-for="m in pager.items.value"
        :key="m.id"
        class="list-group-item px-2 py-1"
        data-test="upgrade-manga"
      >
        <GoToCard
          flat
          :title="m.title"
          :to="{ name: 'library-manga', params: { id: m.id } }"
          data-test="upgrade-goto"
        >
          <template #title
            ><button
              type="button"
              class="btn btn-sm p-0 me-1 text-secondary border-0"
              :aria-expanded="open.has(m.id)"
              :aria-label="t('upgrade.show_plan', { title: m.title })"
              data-test="upgrade-open"
              @click.stop="toggle(m.id)"
            >
              <i
                class="bi"
                :class="open.has(m.id) ? 'bi-chevron-down' : 'bi-chevron-right'"
              /></button
            ><span class="fw-semibold">{{ m.title }}</span></template
          >
          <template #side>
            <span v-for="k in m.kinds" :key="k.kind" class="badge text-bg-secondary"
              >{{ k.kind }} {{ k.chapters }}</span
            >
            <span v-if="m.unfillable?.length" class="badge text-bg-warning">{{
              t('upgrade.no_provider', { n: m.unfillable.length })
            }}</span>
            <button
              v-if="st.allows('POST /v1/library/upgrade') && m.kinds.length"
              class="opens btn btn-sm btn-outline-primary py-0"
              data-test="upgrade-one"
              @click="upgrade(m)"
            >
              {{ t('upgrade.upgrade') }}
            </button>
          </template>
        </GoToCard>
        <div
          v-for="(o, i) in open.has(m.id) ? [open.get(m.id)!] : []"
          :key="i"
          class="mt-2 small"
          data-test="upgrade-detail"
        >
          <LoadState v-if="o.error || !o.manga" :error="o.error" :loading="!o.manga" />
          <template v-else>
            <div v-for="k in o.manga.kinds" :key="k.kind" data-test="upgrade-range">
              {{ t('upgrade.range', { chapters: chaptersLabel(k.ranges), what: k.what }) }}
            </div>
            <div v-if="o.manga.unfillable_ranges" class="text-warning">
              {{
                t('upgrade.unfillable_range', {
                  chapters: chaptersLabel(o.manga.unfillable_ranges)
                })
              }}
            </div>
            <button
              v-if="o.manga.chapters?.length"
              class="btn btn-sm btn-outline-secondary py-0"
              data-test="upgrade-chapters"
              @click="o.chapters = !o.chapters"
            >
              {{
                t(o.chapters ? 'upgrade.hide_chapters' : 'upgrade.show_chapters', {
                  n: o.manga.chapters.length
                })
              }}
            </button>
            <table v-if="o.chapters" class="table table-sm mb-0">
              <tbody>
                <tr v-for="ch in o.manga.chapters" :key="ch.path" data-test="upgrade-chapter">
                  <td>{{ ch.chapter }}</td>
                  <td>
                    <div v-for="c in ch.changes" :key="c.kind">
                      <span class="text-secondary me-2">{{ c.field }}</span>
                      <BeforeAfter v-if="c.after" :from="c.before" :to="c.after" />
                      <span class="text-secondary">{{
                        c.file ? t('upgrade.in_file') : t('upgrade.in_db')
                      }}</span>
                    </div>
                    <div class="text-secondary">
                      <FileChip :path="base(ch.path)" :title="ch.path" /><template v-if="ch.writer">
                        · {{ ch.writer }}</template
                      >
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </template>
        </div>
      </li>
    </ul>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>
</template>

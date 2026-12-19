<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive } from 'vue'
import GoToCard from '@/components/GoToCard.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { MangaUpgrade } from '@/api/schemas'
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
crumbs(() => [{ title: 'Library', to: { name: 'library' } }, { title: 'Upgrade' }])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const toasts = useToasts()
const { data, loading, error } = useLoad(() => ok(client.GET('/v1/library/upgrade')), [() => changes.version])
const pager = usePager(computed(() => data.value?.mangas), 50)
// the chapters without a source id by site: their site tells each one's manga (library ids)
const { data: ids } = useLoad(() => ok(client.GET('/v1/library/ids')), [() => changes.version])

// open are the mangas expanded: their plan with the chapters once loaded, and whether
// the chapters are shown
const open = reactive(new Map<number, { manga?: MangaUpgrade; chapters: boolean; error?: string }>())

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
  plan.open({ title: m ? `Upgrade the chapters of ${m.title}` : 'Upgrade the chapters of every manga', verb: t('plan.verb.upgrade'), run: change('POST', '/library/upgrade', m ? { manga: m.id } : {}) })
}

function lookUp(provider?: string) {
  plan.open({
    title: provider ? `Look up the manga ids of ${provider}'s chapters` : 'Look up the manga ids of every site\'s chapters',
    verb: t('plan.verb.look_up'),
    run: change('POST', '/library/ids', provider ? { providers: [provider] } : {})
  })
}

// why a site's chapters can't be looked up (cant_look_up)
function cantLookUp(why: string): string {
  if (why === 'not_installed') return "can't look up: not installed"
  if (why === 'unsupported') return "can't look up: the site can't tell a chapter's manga"
  return `can't look up: ${why}`
}

async function exportJSON() {
  try {
    const all = await ok(client.GET('/v1/library/upgrade', { params: { query: { chapters: true } } }))
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([JSON.stringify(all, null, 2)], { type: 'application/json' }))
    a.download = 'mangal-upgrade.json'
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    toasts.push('danger', `export: ${e}`)
  }
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center">
    <span class="me-auto" />
    <button class="btn btn-sm btn-outline-secondary" data-test="export" @click="exportJSON">Export</button>
    <button v-if="st.allows('POST /v1/library/upgrade') && data?.kinds.length" class="btn btn-sm btn-outline-primary" data-test="upgrade-all" @click="upgrade()">Upgrade all</button>
  </div>
  <p class="small text-secondary">What the chapters lack of what mangal records of a chapter now (schema {{ data?.schema }}); only a real gain counts. Export has every chapter and field.</p>
  <LoadState :loading="loading && !data" :error="error" />
  <template v-if="data">
    <PlanRows data-test="upgrade-kinds">
      <PlanRow v-for="k in data.kinds" :key="k.kind" :title="k.what">
        <template #badges><span class="badge text-bg-info">{{ k.chapters }} chapters in {{ k.mangas }} mangas</span></template>
      </PlanRow>
      <PlanRow v-if="data.unfillable" title="No provider manga to give">
        <template #badges><span class="badge text-bg-warning">{{ data.unfillable }} chapters, no provider</span></template>
      </PlanRow>
      <PlanRow title="Nothing to do">
        <template #badges><span class="badge text-bg-light border">{{ data.up_to_date }} mangas</span></template>
      </PlanRow>
    </PlanRows>
    <div v-if="ids?.providers.length" class="mb-3" data-test="ids">
      <div class="d-flex flex-wrap gap-2 align-items-center">
        <span class="small me-auto">No provider manga id: the sites can tell each chapter's manga by its address.</span>
        <button v-if="ids.providers.some((p) => !p.cant_look_up) && st.allows('POST /v1/library/ids')" class="opens btn btn-sm btn-outline-primary py-0" data-test="ids-all" @click="lookUp()">Look up all ids</button>
      </div>
      <table class="table table-sm small mb-0">
        <thead>
          <tr><th>Site</th><th>Chapters</th><th>Mangas</th><th></th></tr>
        </thead>
        <tbody>
          <tr v-for="p in ids.providers" :key="p.provider" data-test="ids-provider">
            <td><ProviderName :id="p.provider" /></td>
            <td>{{ p.chapters }}</td>
            <td>{{ p.mangas }}</td>
            <td class="text-end">
              <span v-if="p.cant_look_up" class="text-body-secondary" data-test="ids-cant">{{ cantLookUp(p.cant_look_up) }}</span>
              <button v-else-if="st.allows('POST /v1/library/ids')" class="opens btn btn-sm btn-outline-primary py-0" data-test="ids-one" @click="lookUp(p.provider)">Look up ids</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-for="m in pager.items.value" :key="m.id" class="card mb-2" data-test="upgrade-manga">
      <div class="card-body py-2">
        <GoToCard flat :title="m.title" :to="{ name: 'library-manga', params: { id: m.id } }" data-test="upgrade-goto">
          <template #title><a href="#" class="fw-semibold" data-test="upgrade-open" @click.prevent="toggle(m.id)">{{ m.title }}</a></template>
          <template #side>
            <span v-for="k in m.kinds" :key="k.kind" class="badge text-bg-secondary">{{ k.kind }} {{ k.chapters }}</span>
            <span v-if="m.unfillable?.length" class="badge text-bg-warning">no provider {{ m.unfillable.length }}</span>
            <button v-if="st.allows('POST /v1/library/upgrade') && m.kinds.length" class="btn btn-sm btn-outline-primary py-0" data-test="upgrade-one" @click="upgrade(m)">Upgrade</button>
          </template>
        </GoToCard>
        <div v-for="(o, i) in open.has(m.id) ? [open.get(m.id)!] : []" :key="i" class="mt-2 small" data-test="upgrade-detail">
          <LoadState v-if="o.error || !o.manga" :error="o.error" :loading="!o.manga" />
          <template v-else>
            <div v-for="k in o.manga.kinds" :key="k.kind" data-test="upgrade-range">{{ chaptersLabel(k.ranges) }}: {{ k.what }}</div>
            <div v-if="o.manga.unfillable_ranges" class="text-warning">{{ chaptersLabel(o.manga.unfillable_ranges) }}: no provider to give them a provider manga</div>
            <button v-if="o.manga.chapters?.length" class="btn btn-sm btn-link px-0" data-test="upgrade-chapters" @click="o.chapters = !o.chapters">
              {{ o.chapters ? 'Hide' : 'Show' }} the {{ o.manga.chapters.length }} chapters
            </button>
            <table v-if="o.chapters" class="table table-sm mb-0">
              <tbody>
                <tr v-for="ch in o.manga.chapters" :key="ch.path" data-test="upgrade-chapter">
                  <td>{{ ch.chapter }}</td>
                  <td>
                    <div v-for="c in ch.changes" :key="c.kind">
                      {{ c.field }}<template v-if="c.after">: {{ c.before || '(none)' }} → {{ c.after }}</template> <span class="text-secondary">({{ c.file ? 'file' : 'db' }})</span>
                    </div>
                    <div class="text-secondary">{{ ch.path }}<template v-if="ch.writer"> · {{ ch.writer }}</template></div>
                  </td>
                </tr>
              </tbody>
            </table>
          </template>
        </div>
      </div>
    </div>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>
</template>

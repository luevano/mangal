<script setup lang="ts">
import { computed, reactive } from 'vue'
import { RouterLink } from 'vue-router'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { MangaUpgrade } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'
import { useToasts } from '@/stores/toasts'

// the TUI's and `mangal library upgrade`'s levels: the summary, a manga's ranges, its chapters
crumbs(() => [{ title: 'Library', to: { name: 'library' } }, { title: 'Upgrade' }])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const toasts = useToasts()
const { data, loading, error } = useLoad(() => ok(client.GET('/v1/library/upgrade')), [() => changes.version])
const pager = usePager(computed(() => data.value?.mangas), 50)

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
  plan.open({ title: m ? `Upgrade the chapters of ${m.title}` : 'Upgrade the chapters of every manga', verb: 'Upgrade', run: change('POST', '/library/upgrade', m ? { manga: m.id } : {}) })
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
    <h4 class="me-auto mb-0">Upgrade</h4>
    <button class="btn btn-sm btn-outline-secondary" data-test="export" @click="exportJSON">Export</button>
    <button v-if="st.allows('POST /v1/library/upgrade') && data?.kinds.length" class="btn btn-sm btn-outline-primary" data-test="upgrade-all" @click="upgrade()">Upgrade all</button>
  </div>
  <p class="small text-secondary">What the chapters lack of what mangal records of a chapter now (schema {{ data?.schema }}); only a real gain counts. Export has every chapter and field.</p>
  <LoadState :loading="loading && !data" :error="error" />
  <template v-if="data">
    <ul class="small" data-test="upgrade-kinds">
      <li v-for="k in data.kinds" :key="k.kind">{{ k.what }}: {{ k.chapters }} chapters in {{ k.mangas }} mangas</li>
      <li v-if="data.unfillable" class="text-warning">no provider manga to give (the manga has no source): {{ data.unfillable }} chapters</li>
      <li>nothing to do: {{ data.up_to_date }} mangas</li>
    </ul>
    <div v-for="m in pager.items.value" :key="m.id" class="card mb-2" data-test="upgrade-manga">
      <div class="card-body py-2">
        <div class="d-flex flex-wrap gap-2 align-items-center">
          <a href="#" class="fw-semibold me-auto" data-test="upgrade-open" @click.prevent="toggle(m.id)">{{ m.title }}</a>
          <span v-for="k in m.kinds" :key="k.kind" class="badge text-bg-secondary">{{ k.kind }} {{ k.chapters }}</span>
          <span v-if="m.unfillable?.length" class="badge text-bg-warning">no source {{ m.unfillable.length }}</span>
          <RouterLink :to="{ name: 'library-manga', params: { id: m.id } }" class="small">#{{ m.id }}</RouterLink>
          <button v-if="st.allows('POST /v1/library/upgrade') && m.kinds.length" class="btn btn-sm btn-outline-primary py-0" data-test="upgrade-one" @click="upgrade(m)">Upgrade</button>
        </div>
        <div v-for="(o, i) in open.has(m.id) ? [open.get(m.id)!] : []" :key="i" class="mt-2 small" data-test="upgrade-detail">
          <div v-if="o.error" class="text-danger">{{ o.error }}</div>
          <div v-else-if="!o.manga" class="text-secondary">loading…</div>
          <template v-else>
            <div v-for="k in o.manga.kinds" :key="k.kind" data-test="upgrade-range">chapters {{ k.ranges }}: {{ k.what }}</div>
            <div v-if="o.manga.unfillable_ranges" class="text-warning">chapters {{ o.manga.unfillable_ranges }}: no source to give them a provider manga</div>
            <button v-if="o.manga.chapters?.length" class="btn btn-sm btn-link px-0" data-test="upgrade-chapters" @click="o.chapters = !o.chapters">
              {{ o.chapters ? 'hide' : 'show' }} the {{ o.manga.chapters.length }} chapters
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

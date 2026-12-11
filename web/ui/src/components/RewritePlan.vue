<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import MatchPill from '@/components/MatchPill.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import { useMetadataSources } from '@/composables/metadataSources'
import { rewriteFiles, rewriteSummary, type MetadataRewrite } from '@/composables/rewriteMetadata'
import { usePlan } from '@/stores/plan'

// the rewrite metadata plan in the plan dialog (FolderNamesDialog's parts): a row per manga,
// opened its fields old → new, the files, the metadata used; a removed field can be kept
// (every manga's: the plan comes again)
const props = defineProps<{ rewrites: MetadataRewrite[] }>()
const p = usePlan()
const sources = useMetadataSources()
const cutoff = computed(() => sources.value[0]?.match_score ?? 0.85)

const filter = ref<'changes' | 'all'>('changes')
const shown = computed(() => (filter.value === 'all' ? props.rewrites : props.rewrites.filter((r) => rewriteFiles(r) > 0)))
const summary = computed(() => rewriteSummary(props.rewrites))
const expanded = reactive(new Set<number>())
const toggle = (id: number) => (expanded.has(id) ? expanded.delete(id) : expanded.add(id))

const kept = (name: string) => !!p.spec?.keep?.kept.includes(name)
const base = (path: string) => path.split(/[/\\]/).pop()
const text = (s: string) => s || 'none'
const formats = (r: MetadataRewrite) => [...new Set(r.Skipped?.map((s) => s.Download.Format))].join(', ')
const extra = (r: MetadataRewrite) =>
  [
    ['series.json', r.SeriesJSON],
    ['cover.jpg', r.Cover],
    ['.libmangal.json', r.Marker]
  ] as const
</script>

<template>
  <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
    <span class="small text-secondary me-auto" data-test="rewrite-summary">
      {{ summary.mangas }} {{ summary.mangas === 1 ? 'manga' : 'mangas' }} · {{ summary.files }} files changed · {{ summary.unchanged }} unchanged · {{ summary.skipped }} skipped<template v-if="summary.none"> · {{ summary.none }} without metadata</template>
    </span>
    <div class="btn-group btn-group-sm" role="group" aria-label="Show">
      <button
        v-for="f in ['changes', 'all'] as const"
        :key="f"
        type="button"
        class="btn btn-outline-secondary"
        :class="{ active: filter === f }"
        :aria-pressed="filter === f"
        :data-test="`rewrite-filter-${f}`"
        @click="filter = f"
      >
        {{ f === 'changes' ? 'Changes' : 'All' }}
      </button>
    </div>
  </div>
  <div v-if="!shown.length" class="small text-secondary">No file changes: All lists every manga.</div>
  <ul v-else class="list-group small" data-test="rewrites">
    <li v-for="r in shown" :key="r.Manga.ID" class="list-group-item px-2 py-1" data-test="rewrite-row">
      <button type="button" class="btn btn-link btn-sm text-reset text-decoration-none text-start w-100 p-0 d-flex gap-2 align-items-center" :aria-expanded="expanded.has(r.Manga.ID)" @click="toggle(r.Manga.ID)">
        <i class="bi small" :class="expanded.has(r.Manga.ID) ? 'bi-chevron-down' : 'bi-chevron-right'" />
        <CoverImg size="thumb" :src="coverURL(r.Manga.ID)" />
        <span class="text-break">{{ r.Manga.Title }}</span>
        <span class="ms-auto d-flex flex-wrap gap-1 justify-content-end">
          <span v-if="r.Note" class="badge text-bg-warning">{{ r.Note }}</span>
          <span v-if="r.Chapters?.length" class="badge text-bg-info">{{ r.Chapters.length }} chapter files</span>
          <span v-if="r.Skipped?.length" class="badge text-bg-warning" :title="r.Skipped.map((s) => `${base(s.Download.Path)}: ${s.Why}`).join('\n')">{{ r.Skipped.length }} skipped ({{ formats(r) }})</span>
          <template v-for="[name, writes] in extra(r)" :key="name">
            <span v-if="writes" class="badge text-bg-secondary">{{ name }}</span>
          </template>
          <span v-if="!r.Note && !rewriteFiles(r)" class="badge text-bg-light">unchanged</span>
        </span>
      </button>
      <div v-if="expanded.has(r.Manga.ID)" class="ms-4 my-1" data-test="rewrite-detail">
        <div v-if="r.ID?.raw" class="d-flex flex-wrap gap-2 align-items-center mb-1">
          <span class="text-secondary">From</span>
          <MetaIDBadge :source="r.ID.code" :id="r.ID.raw" />
          <span>“{{ r.Title }}”</span>
          <span v-if="r.Binding" class="text-secondary" data-test="rewrite-origin">
            {{ r.Binding.origin || 'picked' }}<template v-if="r.Binding.origin === 'automatic'"> <MatchPill :score="r.Binding.score ?? 0" :cutoff="cutoff" words /></template
            ><template v-if="r.Binding.approved"> · approved</template>
          </span>
          <span v-else class="text-secondary">the library's own id</span>
          <RouterLink class="ms-auto" :to="{ name: 'library-manga', params: { id: r.Manga.ID } }" @click="p.close()">library manga {{ r.Manga.ID }}</RouterLink>
        </div>
        <table v-if="r.Fields?.length || r.Kept?.length" class="table table-sm small align-middle mb-1" data-test="rewrite-fields">
          <thead>
            <tr>
              <th class="col-fit">ComicInfo.xml</th>
              <th>In the files</th>
              <th>New</th>
              <th class="col-fit text-end">Files</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in r.Fields ?? []" :key="f.Name">
              <td class="fw-semibold">{{ f.Name }}</td>
              <td class="text-secondary"><div class="clamp text-break" :title="f.Old?.join('\n')">{{ (f.Old ?? []).map(text).join(' / ') }}</div></td>
              <td>
                <div v-if="f.New === ''" class="form-check mb-0">
                  <input :id="`keep-${r.Manga.ID}-${f.Name}`" class="form-check-input" type="checkbox" :checked="kept(f.Name)" :disabled="p.step !== 'review'" @change="p.toggleKeep(f.Name)" />
                  <label class="form-check-label" :for="`keep-${r.Manga.ID}-${f.Name}`" title="The new metadata lacks it: removed from the ComicInfo.xml unless kept (in every manga)">
                    <span class="text-danger">removed</span> · keep it
                  </label>
                </div>
                <div v-else class="clamp text-break" :title="f.New"><MarkedChange v-if="f.Old?.length === 1" :from="f.Old[0]!" :to="f.New" /><template v-else>{{ f.New }}</template></div>
              </td>
              <td class="text-end">{{ f.Files }}</td>
            </tr>
            <tr v-for="name in r.Kept ?? []" :key="'kept' + name">
              <td class="fw-semibold">{{ name }}</td>
              <td class="text-secondary">as it is</td>
              <td>
                <div class="form-check mb-0">
                  <input :id="`keep-${r.Manga.ID}-${name}`" class="form-check-input" type="checkbox" checked :disabled="p.step !== 'review'" @change="p.toggleKeep(name)" />
                  <label class="form-check-label" :for="`keep-${r.Manga.ID}-${name}`">kept</label>
                </div>
              </td>
              <td />
            </tr>
          </tbody>
        </table>
        <div v-if="r.Chapters?.length">
          <span class="text-secondary">Rewrites the ComicInfo.xml of</span>
          <ul class="file-list list-unstyled mb-1 ms-2">
            <li v-for="c in r.Chapters" :key="c.Path" class="text-break">{{ base(c.Path) }}</li>
          </ul>
        </div>
        <div v-if="r.Unchanged" class="text-secondary">{{ r.Unchanged }} chapter files have it already</div>
        <ul v-if="r.Skipped?.length" class="list-unstyled mb-1" data-test="rewrite-skipped">
          <li v-for="s in r.Skipped" :key="s.Download.Path" class="text-break"><i class="bi bi-exclamation-triangle text-warning me-1" />skipped {{ base(s.Download.Path) }} ({{ s.Download.Format }}): {{ s.Why }}</li>
        </ul>
        <div v-if="!r.Note" class="d-flex flex-wrap gap-3">
          <span v-for="[name, writes] in extra(r)" :key="name"
            ><span class="font-monospace">{{ name }}</span> <span :class="writes ? 'fw-semibold' : 'text-secondary'">{{ writes ? 'written' : 'as it is' }}</span></span
          >
        </div>
        <ul v-if="r.Warnings?.length" class="list-unstyled mb-0">
          <li v-for="w in r.Warnings" :key="w"><i class="bi bi-exclamation-triangle text-warning me-1" />{{ w }}</li>
        </ul>
      </div>
    </li>
  </ul>
</template>

<style scoped>
.clamp {
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.file-list {
  max-height: 8rem;
  overflow-y: auto;
}
</style>

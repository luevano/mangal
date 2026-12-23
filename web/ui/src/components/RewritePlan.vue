<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import FileChip from '@/components/FileChip.vue'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import MangaChip from '@/components/MangaChip.vue'
import { coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import { rewriteFiles, rewriteSummary, type MetadataRewrite } from '@/composables/rewriteMetadata'
import { usePlan } from '@/stores/plan'

// the rewrite metadata plan in the plan dialog (FolderNamesDialog's parts): a row per manga,
// opened its fields old → new, the files, the metadata used; a removed field can be kept
// (every manga's: the plan comes again)
const props = defineProps<{ rewrites: MetadataRewrite[] }>()
const p = usePlan()
const { t } = useI18n()

const filter = ref<'changes' | 'all'>('changes')
const shown = computed(() =>
  filter.value === 'all' ? props.rewrites : props.rewrites.filter((r) => rewriteFiles(r) > 0)
)
const summary = computed(() => rewriteSummary(props.rewrites))
const expanded = reactive(new Set<number>())
const toggle = (id: number) => (expanded.has(id) ? expanded.delete(id) : expanded.add(id))

const kept = (name: string) => !!p.spec?.keep?.kept.includes(name)
const base = (path: string) => path.split(/[/\\]/).pop()
const text = (s: string) => s || t('rewrite.none_value')
const formats = (r: MetadataRewrite) =>
  [...new Set(r.Skipped?.map((s) => s.Download.Format))].join(', ')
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
      {{
        t(
          'rewrite.summary',
          { files: summary.files, unchanged: summary.unchanged, skipped: summary.skipped },
          summary.mangas
        )
      }}<template v-if="summary.none">{{
        t('rewrite.without_metadata', { n: summary.none })
      }}</template>
    </span>
    <div class="btn-group btn-group-sm" role="group" :aria-label="t('rewrite.show')">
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
        {{ f === 'changes' ? t('rewrite.changes') : t('rewrite.all') }}
      </button>
    </div>
  </div>
  <div v-if="!shown.length" class="small text-secondary">{{ t('rewrite.no_changes') }}</div>
  <ul v-else class="list-group small" data-test="rewrites">
    <li
      v-for="r in shown"
      :key="r.Manga.ID"
      class="list-group-item px-2 py-1"
      data-test="rewrite-row"
    >
      <button
        type="button"
        class="btn btn-link btn-sm text-reset text-decoration-none text-start w-100 p-0 d-flex gap-2 align-items-center"
        :aria-expanded="expanded.has(r.Manga.ID)"
        @click="toggle(r.Manga.ID)"
      >
        <i
          class="bi small"
          :class="expanded.has(r.Manga.ID) ? 'bi-chevron-down' : 'bi-chevron-right'"
        />
        <CoverImg size="thumb" :src="coverURL(r.Manga.ID)" />
        <span class="text-break">{{ r.Manga.Title }}</span>
        <span class="ms-auto d-flex flex-wrap gap-1 justify-content-end">
          <span v-if="r.Note" class="badge text-bg-warning">{{ r.Note }}</span>
          <span v-if="r.Chapters?.length" class="badge text-bg-info">{{
            t('rewrite.chapter_files', { n: r.Chapters.length }, r.Chapters.length)
          }}</span>
          <span
            v-if="r.Skipped?.length"
            class="badge text-bg-warning"
            :title="r.Skipped.map((s) => `${base(s.Download.Path)}: ${s.Why}`).join('\n')"
            >{{ t('rewrite.skipped_count', { n: r.Skipped.length, formats: formats(r) }) }}</span
          >
          <template v-for="[name, writes] in extra(r)" :key="name">
            <span v-if="writes" class="badge text-bg-secondary">{{ name }}</span>
          </template>
          <span v-if="!r.Note && !rewriteFiles(r)" class="badge text-bg-light">{{
            t('rewrite.unchanged')
          }}</span>
        </span>
      </button>
      <UnfoldBox :open="expanded.has(r.Manga.ID)"
        ><div class="ms-4 my-1" data-test="rewrite-detail">
          <div v-if="r.ID?.raw" class="d-flex flex-wrap gap-2 align-items-center mb-1">
            <span class="text-secondary">{{ t('rewrite.from') }}</span>
            <MetaIDBadge
              :source="r.ID.code"
              :id="r.ID.raw"
              :origin="r.Binding?.origin || undefined"
              :score="r.Binding?.score ?? undefined"
              :approved="r.Binding?.approved"
              data-test="rewrite-origin"
            />
            <span>{{ t('rewrite.title', { title: r.Title }) }}</span>
            <span v-if="!r.Binding" class="text-secondary">{{ t('rewrite.own_id') }}</span>
            <MangaChip
              class="ms-auto"
              :id="r.Manga.ID"
              :slug="r.Manga.Slug ?? ''"
              :title="r.Manga.Title"
              @navigate="p.close()"
            />
          </div>
          <table
            v-if="r.Fields?.length || r.Kept?.length"
            class="table table-sm small align-middle mb-1"
            data-test="rewrite-fields"
          >
            <thead>
              <tr>
                <th class="col-fit">ComicInfo.xml</th>
                <th>{{ t('rewrite.column.in_files') }}</th>
                <th>{{ t('rewrite.column.new') }}</th>
                <th class="col-fit text-end">{{ t('rewrite.column.files') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in r.Fields ?? []" :key="f.Name">
                <td class="fw-semibold">{{ f.Name }}</td>
                <td class="text-secondary">
                  <div class="clamp text-break" :title="f.Old?.join('\n')">
                    {{ (f.Old ?? []).map(text).join(' / ') }}
                  </div>
                </td>
                <td>
                  <div v-if="f.New === ''" class="form-check mb-0">
                    <input
                      :id="`keep-${r.Manga.ID}-${f.Name}`"
                      class="form-check-input"
                      type="checkbox"
                      :checked="kept(f.Name)"
                      :disabled="p.step !== 'review'"
                      @change="p.toggleKeep(f.Name)"
                    />
                    <label
                      class="form-check-label"
                      :for="`keep-${r.Manga.ID}-${f.Name}`"
                      :title="t('rewrite.removed_tip')"
                    >
                      <span class="text-danger">{{ t('rewrite.removed') }}</span>
                      {{ t('rewrite.keep_it') }}
                    </label>
                  </div>
                  <div v-else class="clamp text-break" :title="f.New">
                    <MarkedChange
                      v-if="f.Old?.length === 1"
                      :from="f.Old[0]!"
                      :to="f.New"
                    /><template v-else>{{ f.New }}</template>
                  </div>
                </td>
                <td class="text-end">{{ f.Files }}</td>
              </tr>
              <tr v-for="name in r.Kept ?? []" :key="'kept' + name">
                <td class="fw-semibold">{{ name }}</td>
                <td class="text-secondary">{{ t('rewrite.as_it_is') }}</td>
                <td>
                  <div class="form-check mb-0">
                    <input
                      :id="`keep-${r.Manga.ID}-${name}`"
                      class="form-check-input"
                      type="checkbox"
                      checked
                      :disabled="p.step !== 'review'"
                      @change="p.toggleKeep(name)"
                    />
                    <label class="form-check-label" :for="`keep-${r.Manga.ID}-${name}`">{{
                      t('rewrite.kept')
                    }}</label>
                  </div>
                </td>
                <td />
              </tr>
            </tbody>
          </table>
          <div v-if="r.Chapters?.length">
            <span class="text-secondary">{{ t('rewrite.rewrites_of') }}</span>
            <ul class="file-list list-unstyled mb-1 ms-2">
              <li v-for="c in r.Chapters" :key="c.Path">
                <FileChip :path="base(c.Path) ?? c.Path" />
              </li>
            </ul>
          </div>
          <div v-if="r.Unchanged" class="text-secondary">
            {{ t('rewrite.have_it', { n: r.Unchanged }, r.Unchanged) }}
          </div>
          <ul v-if="r.Skipped?.length" class="list-unstyled mb-1" data-test="rewrite-skipped">
            <li v-for="s in r.Skipped" :key="s.Download.Path" class="text-break">
              <i class="bi bi-exclamation-triangle text-warning me-1" /><i18n-t
                keypath="rewrite.skipped_file"
                scope="global"
                ><template #file
                  ><FileChip :path="base(s.Download.Path) ?? s.Download.Path" /></template
                ><template #format>{{ s.Download.Format }}</template
                ><template #why>{{ s.Why }}</template></i18n-t
              >
            </li>
          </ul>
          <div v-if="!r.Note" class="d-flex flex-wrap gap-3">
            <span v-for="[name, writes] in extra(r)" :key="name"
              ><FileChip :path="name" />
              <span :class="writes ? 'fw-semibold' : 'text-secondary'">{{
                writes ? t('rewrite.written') : t('rewrite.as_it_is')
              }}</span></span
            >
          </div>
          <ul v-if="r.Warnings?.length" class="list-unstyled mb-0">
            <li v-for="w in r.Warnings" :key="w">
              <i class="bi bi-exclamation-triangle text-warning me-1" />{{ w }}
            </li>
          </ul>
        </div></UnfoldBox
      >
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

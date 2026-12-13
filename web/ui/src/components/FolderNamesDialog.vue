<script setup lang="ts">
import FileChip from '@/components/FileChip.vue'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import client, { ok } from '@/api/client'
import type { components } from '@/api/mangal'
import ModalShell from '@/components/ModalShell.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import { useAction } from '@/composables/useAction'
import {
  changes,
  filterFolders,
  folderSummary,
  hasGaps,
  insertAt,
  problemText,
  renameAll,
  splitPath,
  type FolderFilter,
  type RenameFolder,
  type TemplateProblem
} from '@/composables/renames'

// the manga folders' name templates (with metadata, and the fallback one without): edit
// them with the reference of what they can use, checked on the server as they're typed;
// what each folder would become (its new name, its provider folder, its chapter files),
// what it lacks; then save them and open the rename plan
type Which = 'manga' | 'fallback'
type Ref = components['schemas']['TemplateRef']
const KEYS: Record<Which, string> = { manga: 'download.manga.name_template', fallback: 'download.manga.name_template_fallback' }
const LABELS: Record<Which, string> = { manga: 'Name template, with metadata', fallback: 'Fallback template, without metadata' }
const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { busy, run } = useAction()

const saved = reactive<Record<Which, string>>({ manga: '', fallback: '' })
const text = reactive<Record<Which, string>>({ manga: '', fallback: '' })
const problems = reactive<Record<Which, TemplateProblem | undefined>>({ manga: undefined, fallback: undefined })
const folders = ref<RenameFolder[]>([])
const error = ref('')
const loading = ref(false)
const dirty = computed(() => text.manga !== saved.manga || text.fallback !== saved.fallback)
// a template that fails on some manga's data (index out of range, ...) is broken too
const failing = computed(() => {
  const out: Record<Which, RenameFolder[]> = { manga: [], fallback: [] }
  for (const f of folders.value) if (f.gaps?.some((g) => g.kind === 'template')) out[f.fallback ? 'fallback' : 'manga'].push(f)
  return out
})
const failText = (w: Which) => {
  const fs = failing.value[w]
  const gap = fs[0]?.gaps?.find((g) => g.kind === 'template')
  return `It fails on ${fs.length === 1 ? '1 manga' : `${fs.length} mangas`} (Gaps lists them), e.g. ${fs[0]?.from}: ${gap?.message}`
}
const invalid = computed(() => !!problems.manga || !!problems.fallback)

const reference = ref<Ref[]>([])
const showRef = ref(false)
const inputs: Record<Which, HTMLInputElement | null> = { manga: null, fallback: null }
const last = ref<Which>('manga')

const filter = ref<FolderFilter>('changes')
const shown = computed(() => filterFolders(folders.value, filter.value))
const summary = computed(() => folderSummary(folders.value))
const expanded = reactive(new Set<string>())

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    expanded.clear()
    filter.value = 'changes'
    error.value = ''
    try {
      const [entries, refs] = await Promise.all([ok(client.GET('/v1/config')), reference.value.length ? reference.value : ok(client.GET('/v1/library/rename/reference'))])
      reference.value = refs
      for (const w of ['manga', 'fallback'] as const) saved[w] = text[w] = String(entries.find((e) => e.key === KEYS[w])?.value ?? '')
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
      return
    }
    await preview()
  }
)
let timer: ReturnType<typeof setTimeout> | undefined
watch(
  () => [text.manga, text.fallback],
  () => {
    clearTimeout(timer)
    timer = setTimeout(preview, 400)
  }
)

// a late answer (an older text's) is dropped
let round = 0
async function preview() {
  const mine = ++round
  loading.value = true
  error.value = ''
  try {
    const body = { manga_template: text.manga !== saved.manga ? text.manga : undefined, fallback_template: text.fallback !== saved.fallback ? text.fallback : undefined }
    const r = await ok(client.POST('/v1/library/rename/preview', { body }))
    if (mine !== round) return
    problems.manga = r.manga_error
    problems.fallback = r.fallback_error
    if (!r.manga_error && !r.fallback_error) folders.value = r.folders
  } catch (e) {
    if (mine === round) {
      error.value = e instanceof Error ? e.message : String(e)
      folders.value = []
    }
  } finally {
    if (mine === round) loading.value = false
  }
}

// what a reference entry inserts: a field in its braces, a function's whole example
const snippet = (r: Ref) => (r.func ? r.expr : `{{ ${r.expr} }}`)

// a reference entry into the template last typed in, at its caret
async function insert(r: Ref) {
  const w = last.value
  const el = inputs[w]
  const [next, caret] = insertAt(text[w], el?.selectionStart ?? text[w].length, el?.selectionEnd ?? text[w].length, snippet(r))
  text[w] = next
  await nextTick()
  el?.focus()
  el?.setSelectionRange(caret, caret)
}

function toggle(f: RenameFolder) {
  if (expanded.has(f.from)) expanded.delete(f.from)
  else expanded.add(f.from)
}

async function apply() {
  for (const w of ['manga', 'fallback'] as const) {
    if (text[w] === saved[w]) continue
    const done = await run(
      () => ok(client.PUT('/v1/config/{key}', { params: { path: { key: KEYS[w] } }, body: { value: text[w] } })),
      () => `${KEYS[w]} saved`
    )
    if (!done) return
    saved[w] = text[w]
  }
  emit('close')
  renameAll()
}
</script>

<template>
  <ModalShell title="Rename folders and chapters" :open="open" size="xl" data-test="folder-names" @close="emit('close')">
    <div v-for="w in ['manga', 'fallback'] as const" :key="w" class="mb-2">
      <label class="form-label small text-secondary mb-1" :for="`fn-${w}`">{{ LABELS[w] }} (<code>{{ KEYS[w] }}</code>)</label>
      <input
        :id="`fn-${w}`"
        :ref="(el) => (inputs[w] = el as HTMLInputElement | null)"
        v-model="text[w]"
        class="form-control font-monospace"
        :class="{ 'is-invalid': problems[w] || failing[w].length }"
        spellcheck="false"
        :data-test="w === 'manga' ? 'folder-template' : 'folder-fallback'"
        @focus="last = w"
      />
      <div v-if="problems[w]" class="invalid-feedback" data-test="template-error">{{ problemText(problems[w]!) }}</div>
      <div v-else-if="failing[w].length" class="invalid-feedback" data-test="template-fails">{{ failText(w) }}</div>
    </div>
    <button type="button" class="btn btn-link btn-sm text-reset text-decoration-none fw-semibold px-0" :aria-expanded="showRef" data-test="template-reference-toggle" @click="showRef = !showRef">
      <i class="bi small me-1" :class="showRef ? 'bi-chevron-down' : 'bi-chevron-right'" />Fields and functions
      <span class="small text-secondary fw-normal">click one to insert it; examples for One Piece on MangaDex</span>
    </button>
    <div v-if="showRef" class="template-ref border rounded mb-2" data-test="template-reference">
      <table class="table table-sm small align-middle mb-0">
        <tbody>
          <tr v-for="r in reference" :key="r.expr">
            <td>
              <button type="button" class="btn btn-link btn-sm p-0 font-monospace text-start" :title="`Insert into the ${last === 'manga' ? 'name' : 'fallback'} template`" @click="insert(r)">
                {{ snippet(r) }}
              </button>
            </td>
            <td>
              {{ r.description }}
              <span v-if="r.metadata" class="text-secondary" title="Empty in the fallback template: wrap it in {{ with .Metadata }}…{{ end }}">(metadata)</span>
            </td>
            <td class="text-secondary text-break font-monospace">{{ r.example }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="error" class="alert alert-danger small mt-2 mb-0">{{ error }}</div>
    <div v-else-if="invalid" class="small text-danger mt-2">Fix the template to see the folders.</div>
    <div v-else class="mt-2">
      <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
        <span class="small text-secondary me-auto" data-test="folder-summary">
          <template v-if="loading">Working out the names…</template>
          <template v-else>
            {{ summary.renamed }} renamed · {{ summary.moved }} moved to another provider folder · {{ summary.chapters }} only chapter files ·
            {{ summary.gaps }} with gaps · {{ summary.unchanged }} unchanged
          </template>
        </span>
        <div class="btn-group btn-group-sm" role="group" aria-label="Show">
          <button
            v-for="f in ['changes', 'gaps', 'all'] as const"
            :key="f"
            type="button"
            class="btn btn-outline-secondary"
            :class="{ active: filter === f }"
            :aria-pressed="filter === f"
            :data-test="`folder-filter-${f}`"
            @click="filter = f"
          >
            {{ f === 'changes' ? 'Changes' : f === 'gaps' ? 'Gaps' : 'All' }}
          </button>
        </div>
      </div>
      <div v-if="!loading && !shown.length" class="small text-secondary">
        {{ filter === 'changes' ? 'Every folder has its name already.' : filter === 'gaps' ? 'No folder lacks anything.' : 'No manga folders.' }}
      </div>
      <ul v-else class="list-group small" data-test="folder-renames">
        <li v-for="f in shown" :key="f.from" class="list-group-item px-2 py-1" data-test="folder-row">
          <button type="button" class="btn btn-link btn-sm text-reset text-decoration-none text-start w-100 p-0 d-flex gap-2 align-items-baseline" :aria-expanded="expanded.has(f.from)" @click="toggle(f)">
            <i class="bi small" :class="expanded.has(f.from) ? 'bi-chevron-down' : 'bi-chevron-right'" />
            <span class="text-break">
              <template v-if="f.renamed">
                <span class="text-secondary">{{ splitPath(f.from)[1] }}</span> → <MarkedChange :from="splitPath(f.from)[1]" :to="splitPath(f.to)[1]" />
              </template>
              <template v-else>{{ splitPath(f.from)[1] }}</template>
            </span>
            <span class="ms-auto d-flex flex-wrap gap-1 justify-content-end">
              <span v-if="f.moved" class="badge text-bg-info" title="Moves to another provider folder"><i class="bi bi-folder-symlink me-1" />{{ splitPath(f.from)[0] || '(top)' }} → {{ splitPath(f.to)[0] || '(top)' }}</span>
              <span v-if="f.chapters?.length" class="badge text-bg-secondary">{{ f.chapters.length }} chapter files</span>
              <span v-if="f.skip" class="badge text-bg-danger">not renamed</span>
              <span v-if="f.gaps?.length" class="badge text-bg-warning">{{ f.gaps.length }} {{ f.gaps.length === 1 ? 'gap' : 'gaps' }}</span>
              <span v-if="!changes(f) && !hasGaps(f)" class="badge text-bg-light">unchanged</span>
            </span>
          </button>
          <div v-if="expanded.has(f.from)" class="folder-detail ms-4 my-1" data-test="folder-detail">
            <div><span class="text-secondary">From</span> <FileChip :path="f.from" /></div>
            <div v-if="f.to !== f.from">
              <span class="text-secondary">To</span>
              <FileChip :path="f.to"
                ><template v-if="splitPath(f.to)[0]"><MarkedChange :from="splitPath(f.from)[0]" :to="splitPath(f.to)[0]" />/</template><MarkedChange :from="splitPath(f.from)[1]" :to="splitPath(f.to)[1]"
              /></FileChip>
            </div>
            <div v-if="f.skip" class="text-danger">Not renamed: {{ f.skip }}</div>
            <div class="d-flex flex-wrap gap-2 align-items-center">
              <span class="text-secondary">Named from</span>
              <MetaIDBadge v-if="f.metadata_code && f.metadata_id" :source="f.metadata_code" :id="f.metadata_id" />
              <span v-else>the fallback template: no metadata</span>
              <RouterLink v-if="f.manga" :to="{ name: 'library-manga', params: { id: f.manga } }" @click="emit('close')">library manga {{ f.manga }}</RouterLink>
            </div>
            <ul v-if="f.gaps?.length" class="list-unstyled mb-0" data-test="folder-gaps">
              <li v-for="g in f.gaps" :key="g.kind + g.message"><i class="bi bi-exclamation-triangle text-warning me-1" />{{ g.message }}</li>
            </ul>
            <template v-if="f.chapters?.length">
              <div class="text-secondary">Chapter files</div>
              <ul class="list-unstyled mb-0 ms-2">
                <li v-for="c in f.chapters" :key="c.from" class="text-break">
                  <span class="text-secondary">{{ c.from }}</span> →
                  <template v-if="c.skip"><span class="text-danger">kept: {{ c.skip }}</span></template>
                  <MarkedChange v-else :from="c.from" :to="c.to" />
                </li>
              </ul>
            </template>
          </div>
        </li>
      </ul>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
      <button type="button" class="opens btn btn-warning" :disabled="busy || loading || invalid || !!failing.manga.length || !!failing.fallback.length || !!error" data-test="folder-apply" @click="apply">
        {{ dirty ? 'Save and rename' : 'Rename' }}
      </button>
    </template>
  </ModalShell>
</template>

<style scoped>
.template-ref {
  max-height: 16rem;
  overflow-y: auto;
}
</style>

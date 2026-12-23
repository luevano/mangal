<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import type { components } from '@/api/mangal'
import ModalShell from '@/components/ModalShell.vue'
import RenameFolders from '@/components/RenameFolders.vue'
import { useAction } from '@/composables/useAction'
import {
  insertAt,
  problemText,
  renameAll,
  type RenameFolder,
  type TemplateProblem
} from '@/composables/renames'

// the manga folders' name templates (with metadata, and the fallback one without): edit
// them with the reference of what they can use, checked on the server as they're typed;
// what each folder would become (its new name, its provider folder, its chapter files),
// what it lacks; then save them and open the rename plan
type Which = 'manga' | 'fallback'
type Ref = components['schemas']['TemplateRef']
const KEYS: Record<Which, string> = {
  manga: 'download.manga.name_template',
  fallback: 'download.manga.name_template_fallback'
}
const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { busy, run } = useAction()
const { t } = useI18n()
// the metadata block a field needs in the fallback template
const metadataBlock = { open: '{{ with .Metadata }}', close: '{{ end }}' }

const saved = reactive<Record<Which, string>>({ manga: '', fallback: '' })
const text = reactive<Record<Which, string>>({ manga: '', fallback: '' })
const problems = reactive<Record<Which, TemplateProblem | undefined>>({
  manga: undefined,
  fallback: undefined
})
const folders = ref<RenameFolder[]>([])
const error = ref('')
const loading = ref(false)
const dirty = computed(() => text.manga !== saved.manga || text.fallback !== saved.fallback)
// a template that fails on some manga's data (index out of range, ...) is broken too
const failing = computed(() => {
  const out: Record<Which, RenameFolder[]> = { manga: [], fallback: [] }
  for (const f of folders.value)
    if (f.gaps?.some((g) => g.kind === 'template')) out[f.fallback ? 'fallback' : 'manga'].push(f)
  return out
})
const failText = (w: Which) => {
  const fs = failing.value[w]
  const gap = fs[0]?.gaps?.find((g) => g.kind === 'template')
  return t(
    'rename.template.fails',
    { folder: fs[0]?.from ?? '', message: gap?.message ?? '' },
    fs.length
  )
}
const invalid = computed(() => !!problems.manga || !!problems.fallback)

const reference = ref<Ref[]>([])
const showRef = ref(false)
const inputs: Record<Which, HTMLInputElement | null> = { manga: null, fallback: null }
const last = ref<Which>('manga')

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    error.value = ''
    try {
      const [entries, refs] = await Promise.all([
        ok(client.GET('/v1/config')),
        reference.value.length ? reference.value : ok(client.GET('/v1/library/rename/reference'))
      ])
      reference.value = refs
      for (const w of ['manga', 'fallback'] as const)
        saved[w] = text[w] = String(entries.find((e) => e.key === KEYS[w])?.value ?? '')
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
    const body = {
      manga_template: text.manga !== saved.manga ? text.manga : undefined,
      fallback_template: text.fallback !== saved.fallback ? text.fallback : undefined
    }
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
  const [next, caret] = insertAt(
    text[w],
    el?.selectionStart ?? text[w].length,
    el?.selectionEnd ?? text[w].length,
    snippet(r)
  )
  text[w] = next
  await nextTick()
  el?.focus()
  el?.setSelectionRange(caret, caret)
}

async function apply() {
  for (const w of ['manga', 'fallback'] as const) {
    if (text[w] === saved[w]) continue
    const done = await run(
      () =>
        ok(
          client.PUT('/v1/config/{key}', {
            params: { path: { key: KEYS[w] } },
            body: { value: text[w] }
          })
        ),
      () => t('rename.template.saved', { key: KEYS[w] })
    )
    if (!done) return
    saved[w] = text[w]
  }
  emit('close')
  renameAll()
}
</script>

<template>
  <ModalShell
    :title="t('rename.template.title')"
    :open="open"
    size="large"
    data-test="folder-names"
    @close="emit('close')"
  >
    <div v-for="w in ['manga', 'fallback'] as const" :key="w" class="mb-2">
      <label class="form-label small text-secondary mb-1" :for="`fn-${w}`"
        ><i18n-t keypath="rename.template.label" scope="global"
          ><template #label>{{ t(`rename.template.${w}`) }}</template
          ><template #key
            ><code>{{ KEYS[w] }}</code></template
          ></i18n-t
        ></label
      >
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
      <div v-if="problems[w]" class="invalid-feedback" data-test="template-error">
        {{ problemText(problems[w]!) }}
      </div>
      <div v-else-if="failing[w].length" class="invalid-feedback" data-test="template-fails">
        {{ failText(w) }}
      </div>
    </div>
    <button
      type="button"
      class="btn btn-link btn-sm text-reset text-decoration-none fw-semibold px-0"
      :aria-expanded="showRef"
      data-test="template-reference-toggle"
      @click="showRef = !showRef"
    >
      <i class="bi small me-1" :class="showRef ? 'bi-chevron-down' : 'bi-chevron-right'" />{{
        t('rename.template.reference')
      }}
      <span class="small text-secondary fw-normal">{{ t('rename.template.reference_note') }}</span>
    </button>
    <UnfoldBox :open="showRef"
      ><div class="template-ref border rounded mb-2" data-test="template-reference">
        <table class="table table-sm small align-middle mb-0">
          <tbody>
            <tr v-for="r in reference" :key="r.expr">
              <td>
                <button
                  type="button"
                  class="btn btn-link btn-sm p-0 font-monospace text-start"
                  :title="
                    t(
                      last === 'manga'
                        ? 'rename.template.insert_name'
                        : 'rename.template.insert_fallback'
                    )
                  "
                  @click="insert(r)"
                >
                  {{ snippet(r) }}
                </button>
              </td>
              <td>
                {{ r.description }}
                <span
                  v-if="r.metadata"
                  class="text-secondary"
                  :title="t('rename.template.metadata_tip', metadataBlock)"
                  >{{ t('rename.template.metadata') }}</span
                >
              </td>
              <td class="text-secondary text-break font-monospace">{{ r.example }}</td>
            </tr>
          </tbody>
        </table>
      </div></UnfoldBox
    >

    <div v-if="error" class="alert alert-danger small mt-2 mb-0">{{ error }}</div>
    <div v-else-if="invalid" class="small text-danger mt-2">{{ t('rename.template.fix') }}</div>
    <div v-else class="mt-2">
      <RenameFolders :folders="folders" :loading="loading" @navigate="emit('close')" />
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button
        type="button"
        class="opens btn btn-warning"
        :disabled="
          busy ||
          loading ||
          invalid ||
          !!failing.manga.length ||
          !!failing.fallback.length ||
          !!error
        "
        data-test="folder-apply"
        @click="apply"
      >
        {{ dirty ? t('rename.template.save_and_rename') : t('rename.template.rename') }}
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

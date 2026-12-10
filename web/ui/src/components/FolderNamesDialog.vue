<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import ModalShell from '@/components/ModalShell.vue'
import SettingLink from '@/components/SettingLink.vue'
import { useAction } from '@/composables/useAction'
import { renameAll, renameRows, type RenameRow } from '@/composables/renames'

// the manga folders' name template: edit it, see what each folder would be renamed to (the
// part that changes marked), then save it and open the rename plan
const KEY = 'download.manga.name_template'
const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { busy, run } = useAction()

const saved = ref('')
const text = ref('')
const rows = ref<RenameRow[]>([])
const error = ref('')
const loading = ref(false)
const dirty = computed(() => text.value !== saved.value)

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    const entries = await ok(client.GET('/v1/config'))
    saved.value = text.value = String(entries.find((e) => e.key === KEY)?.value ?? '')
    await preview()
  }
)
let timer: ReturnType<typeof setTimeout> | undefined
watch(text, () => {
  clearTimeout(timer)
  timer = setTimeout(preview, 400)
})

// a late answer (an older text's) is dropped
let round = 0
async function preview() {
  const mine = ++round
  loading.value = true
  error.value = ''
  try {
    const r = await change('POST', '/library/rename', dirty.value ? { manga_template: text.value } : {})(false, {})
    if (mine === round) rows.value = renameRows(r.plan?.lines ?? [])
  } catch (e) {
    if (mine === round) {
      error.value = e instanceof Error ? e.message : String(e)
      rows.value = []
    }
  } finally {
    if (mine === round) loading.value = false
  }
}

async function apply() {
  if (dirty.value) {
    const done = await run(
      () => ok(client.PUT('/v1/config/{key}', { params: { path: { key: KEY } }, body: { value: text.value } })),
      () => `${KEY} saved`
    )
    if (!done) return
  }
  emit('close')
  renameAll()
}
</script>

<template>
  <ModalShell title="Rename folders and chapters" :open="open" size="xl" data-test="folder-names" @close="emit('close')">
    <label class="form-label small text-secondary" for="fn-template">
      The manga folders' name template (<code>{{ KEY }}</code>), with the primary metadata; folders without metadata keep the fallback one
      <SettingLink setting="download.manga.name_template_fallback" icon="bi-gear" />
    </label>
    <input id="fn-template" v-model="text" class="form-control font-monospace" spellcheck="false" data-test="folder-template" />
    <div class="small text-secondary mt-1">
      e.g. <code v-pre>{{ .Name | sanitize }}</code> (Title (year) [alid-N]), the default, <code v-pre>{{ .Metadata.Title }}</code>,
      <code v-pre>{{ .Metadata.StartDate.Year }}</code>
    </div>
    <div v-if="error" class="alert alert-danger small mt-3 mb-0">{{ error }}</div>
    <div v-else class="mt-3">
      <div class="small text-secondary mb-1">
        {{ loading ? 'Working out the names…' : rows.length ? `${rows.length} folders would be renamed` : 'Every folder has this name already.' }}
      </div>
      <table v-if="rows.length" class="table table-sm small mb-0" data-test="folder-renames">
        <tbody>
          <tr v-for="r in rows" :key="r.from">
            <td class="text-secondary text-break">{{ r.from }}</td>
            <td class="text-break">{{ r.changed[0] }}<mark class="px-0">{{ r.changed[1] }}</mark>{{ r.changed[2] }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">Cancel</button>
      <button type="button" class="opens btn btn-warning" :disabled="busy || loading || !!error" data-test="folder-apply" @click="apply">
        {{ dirty ? 'Save and rename' : 'Rename' }}
      </button>
    </template>
  </ModalShell>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { errorMessage } from '@/api/errors'
import type { Preview } from '@/api/schemas'
import CompareDialog from '@/components/CompareDialog.vue'
import ModalShell from '@/components/ModalShell.vue'
import { chapterNumber } from '@/components/plan/types'
import { size } from '@/composables/format'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

// a repack's preview (ui-decisions.md "Preview before keeping"): waits while the server makes
// it, then the compare of the chapter and the preview with Keep (the keep's plan, journaled
// and undoable) and Discard (its memory freed). Closing it discards it too: a preview is
// only held to be looked at.
const props = defineProps<{ id: string; manga: number; title: string; version?: number }>()
const emit = defineEmits<{ close: [] }>()

const preview = ref<Preview>()
const error = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let gone = false
async function poll() {
  try {
    preview.value = await ok(
      client.GET('/v1/library/previews/{preview}', { params: { path: { preview: props.id } } })
    )
    error.value = ''
  } catch (e) {
    error.value = errorMessage(e)
    return
  }
  if (preview.value.state === 'making' && !gone) timer = setTimeout(poll, 1000)
}
watch(
  () => props.id,
  () => {
    clearTimeout(timer)
    preview.value = undefined
    void poll()
  },
  { immediate: true }
)
onBeforeUnmount(() => {
  gone = true
  clearTimeout(timer)
})

const chapter = computed(() => (preview.value ? chapterNumber(preview.value.chapter) : ''))

async function discard() {
  emit('close')
  try {
    await client.DELETE('/v1/library/previews/{preview}', {
      params: { path: { preview: props.id } }
    })
  } catch {
    // gone already (expired): nothing held
  }
}
function keep() {
  const id = props.id
  usePlan().open({
    close: () => emit('close'),
    title: t('preview.keep_title', { chapter: chapter.value, title: props.title }),
    verb: t('plan.verb.keep'),
    run: change('POST', `/library/previews/${encodeURIComponent(id)}/keep`)
  })
}
</script>

<template>
  <CompareDialog
    v-if="preview?.state === 'ready'"
    open
    :manga="manga"
    :path="preview.path"
    :left="
      version ? { label: t('preview.the_version'), version } : { label: t('preview.chapter_now') }
    "
    :right="{
      label: t('preview.label', {
        steps: preview.steps?.join(', ') || t('preview.repacked'),
        size: size(preview.bytes)
      }),
      preview: preview.id,
      pages: preview.pages
    }"
    @close="discard"
  >
    <template #footer>
      <span class="small text-secondary me-auto">{{ t('preview.held') }}</span>
      <button
        type="button"
        class="btn btn-outline-secondary"
        data-test="preview-discard"
        @click="discard"
      >
        {{ t('preview.discard') }}
      </button>
      <button type="button" class="btn btn-primary opens" data-test="preview-keep" @click="keep">
        {{ t('preview.keep') }}
      </button>
    </template>
  </CompareDialog>
  <ModalShell
    v-else
    :title="
      chapter ? t('preview.title_chapter', { title, chapter }) : t('preview.title', { title })
    "
    open
    data-test="preview-dialog"
    @close="discard"
  >
    <div v-if="error" class="alert alert-danger mb-0" data-test="preview-error">{{ error }}</div>
    <div
      v-else-if="preview?.state === 'failed'"
      class="alert alert-danger mb-0"
      data-test="preview-failed"
    >
      {{ t('preview.failed', { error: preview.error }) }}
    </div>
    <div v-else class="text-secondary" data-test="preview-making">
      <span class="spinner-border spinner-border-sm me-2" />{{ t('preview.making') }}
    </div>
    <template #footer>
      <button
        type="button"
        class="btn btn-outline-secondary"
        data-test="preview-discard"
        @click="discard"
      >
        {{ t('preview.discard') }}
      </button>
    </template>
  </ModalShell>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { fetchJSON, ok } from '@/api/client'
import type { LibraryCover } from '@/api/schemas'
import { coverFileURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import ModalShell from '@/components/ModalShell.vue'
import { byEdition, num } from '@/composables/format'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'

const { t } = useI18n()

// an image put in as a page: one of the manga's covers, or an uploaded one. max: the pages it
// may go after (a chapter's); without it only the image is asked (a cover in front). volume:
// its covers first
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  max?: number
  volume?: number
}>()
const emit = defineEmits<{ close: []; add: [cover: number, after: number] }>()
const after = ref(0)
watch(
  () => props.open,
  () => (after.value = 0)
)
const covers = useLoad(
  () =>
    props.open
      ? ok(client.GET('/v1/library/mangas/{id}/covers', { params: { path: { id: props.manga } } }))
      : Promise.resolve(undefined),
  [() => props.open]
)
const own = (c: LibraryCover) => Number(props.volume !== undefined && c.volume === props.volume)
const list = computed(() =>
  [...(covers.data.value?.covers ?? [])].sort(
    (a, b) => own(b) - own(a) || (a.volume ?? 0) - (b.volume ?? 0) || byEdition()(a, b)
  )
)
const add = (cover: number) => emit('add', cover, Number(after.value) || 0)
const action = useAction()
async function upload(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  const c = await action.run(() =>
    fetchJSON<LibraryCover>(`/api/v1/library/mangas/${props.manga}/covers?page=true`, {
      method: 'POST',
      body: file,
      headers: { 'Content-Type': 'application/octet-stream' }
    })
  )
  input.value = ''
  if (c) add(c.data.id)
}
</script>

<template>
  <ModalShell
    :title="title"
    :open="open"
    size="medium"
    data-test="add-page-dialog"
    @close="emit('close')"
  >
    <div class="d-flex flex-wrap align-items-center gap-2 mb-2 small">
      <template v-if="max !== undefined">
        <label for="add-after">{{ t('repack.add_after') }}</label>
        <input
          id="add-after"
          v-model="after"
          type="number"
          min="0"
          :max="max"
          class="form-control form-control-sm add-after"
          data-test="repack-after"
        />
      </template>
      <label class="btn btn-sm btn-outline-secondary ms-auto mb-0">
        <i class="bi bi-upload me-1" />{{ t('repack.upload_page') }}
        <input
          type="file"
          accept="image/jpeg,image/png,image/gif,image/webp"
          class="visually-hidden"
          data-test="repack-upload"
          @change="upload"
        />
      </label>
    </div>
    <div class="small text-secondary mb-2">{{ t('repack.pick_cover') }}</div>
    <div class="d-flex flex-wrap gap-2">
      <button
        v-for="c in list"
        :key="c.id"
        type="button"
        class="btn p-0"
        data-test="repack-cover"
        @click="add(c.id)"
      >
        <CoverImg size="pick" :src="coverFileURL(manga, c.id)" />
        <span class="d-block small text-secondary">{{
          c.volume ? t('volumes.volume', { n: num(c.volume) }) : '–'
        }}</span>
        <span v-if="c.width" class="d-block small text-secondary"
          >{{ c.width }}×{{ c.height }}</span
        >
      </button>
    </div>
  </ModalShell>
</template>

<style scoped>
.add-after {
  width: 5rem;
}
</style>

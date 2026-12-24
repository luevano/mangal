<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { change } from '@/api/changes'
import client, { ok } from '@/api/client'
import type { Layout, RepackInsert, VolumeEntry } from '@/api/schemas'
import { coverFileURL } from '@/api/urls'
import AddPageDialog from '@/components/AddPageDialog.vue'
import FormModal from '@/components/FormModal.vue'
import HelpText from '@/components/HelpText.vue'
import NameTemplate from '@/components/NameTemplate.vue'
import PageGrid from '@/components/PageGrid.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import VolumeFileFields from '@/components/VolumeFileFields.vue'
import { useChapterPages } from '@/composables/chapterPages'
import { num } from '@/composables/format'
import {
  choiceOf,
  mangaProfileName,
  missingUpscaler,
  requestOf,
  resolve,
  useMemoryEstimate,
  type ProcessingChoice
} from '@/composables/processing'
import { useLoad } from '@/composables/useLoad'
import { usePlan } from '@/stores/plan'
import { useProfiles } from '@/stores/profiles'

const { t } = useI18n()

// a volume's file made by hand: its covers in front, every chapter's pages (left out, added),
// what's done to them and the file itself; the repack's pieces, for a whole volume. It starts
// as it was made, else as the layout would make it
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  volume: VolumeEntry
  layout: Layout
}>()
const emit = defineEmits<{ close: [] }>()

const covers = ref<number[]>([])
const removed = reactive<Record<string, number[]>>({})
const added = reactive<Record<string, RepackInsert[]>>({})
const choice = ref<ProcessingChoice>({ pick: 'none' })
const processCovers = ref(false)
const file = ref({ format: 'CBZ', pack: false, cover_file: true })
const chapters = computed(() => props.volume.book?.chapters ?? [])
watch(
  () => props.open,
  (open) => {
    if (!open) return
    const make = props.volume.make
    const from = make ?? props.layout
    covers.value = [...(make?.covers ?? props.volume.book?.covers ?? [])]
    for (const c of chapters.value) {
      // one that's only inside the file has them applied already
      const was = c.packed ? undefined : make?.chapters?.find((x) => x.path === c.path)
      removed[c.path] = [...(was?.remove ?? [])]
      added[c.path] = [...(was?.insert ?? [])]
    }
    choice.value = from.process ? choiceOf(from.process) : { pick: 'none' }
    processCovers.value = !!from.process_covers
    file.value = {
      format: from.format || 'CBZ',
      pack: !!from.pack,
      cover_file: !!from.cover_file
    }
  },
  { immediate: true }
)
const pages = useChapterPages(
  () => props.manga,
  () => (props.open ? chapters.value.map((c) => c.path) : [])
)
const left = (path: string) =>
  (pages.value[path]?.n ?? 0) - (removed[path]?.length ?? 0) + (added[path]?.length ?? 0)

// what's being added to: a chapter, or the covers
const adding = ref<{ path?: string }>()
function add(cover: number, after: number) {
  const path = adding.value?.path
  if (path) added[path] = [...(added[path] ?? []), { after, cover }]
  else covers.value = [...covers.value, cover]
  adding.value = undefined
}

const versions = useLoad(
  () =>
    props.open
      ? ok(
          client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: props.manga } } })
        )
      : Promise.resolve(undefined),
  [() => props.open]
)
const info = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)),
  [() => props.open]
)
const profiles = useProfiles()
const sources = computed(() => ({
  manga: versions.data.value?.effective,
  default: info.data.value?.default,
  profiles: profiles.list
}))
const steps = computed(() => requestOf(choice.value, sources.value))
const memory = useMemoryEstimate(
  () => (props.open ? props.manga : undefined),
  () => chapters.value.map((c) => c.path),
  () => steps.value
)
const blocked = computed(
  () => !!missingUpscaler(resolve(choice.value, sources.value), info.data.value?.upscalers)
)

function submit() {
  const n = num(props.volume.number)
  usePlan().open({
    close: () => emit('close'),
    title: t('volumes.make.plan_title', { n, title: props.title }),
    verb: t(props.volume.file ? 'volumes.make.verb_again' : 'volumes.make.verb'),
    run: change('POST', '/library/layout', {
      mangas: [props.manga],
      volumes: [props.volume.number],
      make: {
        ...file.value,
        covers: covers.value,
        chapters: chapters.value
          .map((c) => ({ path: c.path, remove: removed[c.path], insert: added[c.path] }))
          .filter((c) => c.remove?.length || c.insert?.length),
        process: steps.value,
        process_covers: (!!steps.value && processCovers.value) || undefined
      }
    })
  })
}
</script>

<template>
  <FormModal
    :title="t('volumes.make.title', { n: num(volume.number), title })"
    :open="open"
    :submit-text="t('repack.plan')"
    :disabled="blocked"
    size="large"
    data-test="volume-builder"
    @close="emit('close')"
    @submit="submit"
  >
    <HelpText class="mt-0 mb-2"
      >{{ t('volumes.make.help')
      }}<template v-if="volume.file?.packed"
        >&#32;{{ t('volumes.make.help_packed') }}</template
      ></HelpText
    >

    <div class="head">
      <span class="fw-semibold">{{ t('volumes.make.covers') }}</span>
      <span class="text-secondary">{{
        covers.length ? t('volumes.make.covers_help') : t('volumes.make.no_covers')
      }}</span>
      <button
        type="button"
        class="opens btn btn-sm btn-outline-secondary py-0 ms-auto"
        data-test="builder-add-cover"
        @click="adding = {}"
      >
        <i class="bi bi-plus-lg me-1" />{{ t('volumes.make.add_cover') }}
      </button>
    </div>
    <div v-if="covers.length" class="covers mb-3">
      <button
        v-for="(c, i) in covers"
        :key="`${c}/${i}`"
        type="button"
        class="cover btn p-0"
        :title="t('volumes.make.remove_cover')"
        :aria-label="t('volumes.make.remove_cover')"
        data-test="builder-cover"
        @click="covers = covers.filter((_, x) => x !== i)"
      >
        <img :src="coverFileURL(manga, c)" alt="" />
        <span class="num"><i class="bi bi-x-lg" /></span>
      </button>
    </div>

    <section v-for="c in chapters" :key="c.path" class="mb-3" data-test="builder-chapter">
      <div class="head">
        <span class="fw-semibold">{{ t('volumes.preview.chapter', { n: num(c.number) }) }}</span>
        <span v-if="c.title" class="text-break">{{ c.title }}</span>
        <span v-if="!pages[c.path]" class="spinner-border spinner-border-sm text-secondary" />
        <span v-else-if="pages[c.path]!.n" class="text-secondary" data-test="builder-pages">{{
          left(c.path) === pages[c.path]!.n && !removed[c.path]?.length
            ? t('volumes.preview.pages', pages[c.path]!.n)
            : t('volumes.make.pages_left', { left: left(c.path), all: pages[c.path]!.n })
        }}</span>
        <button
          v-if="pages[c.path]?.n"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0 ms-auto"
          data-test="builder-add-page"
          @click="adding = { path: c.path }"
        >
          <i class="bi bi-plus-lg me-1" />{{ t('repack.add_page') }}
        </button>
      </div>
      <div v-if="pages[c.path]?.error" class="small text-danger">{{ pages[c.path]!.error }}</div>
      <PageGrid
        v-else-if="pages[c.path]"
        :removed="removed[c.path] ?? []"
        :added="added[c.path] ?? []"
        :manga="manga"
        :path="c.path"
        :page-key="pages[c.path]!.key"
        :count="pages[c.path]!.n"
        @update:removed="(v) => (removed[c.path] = v)"
        @update:added="(v) => (added[c.path] = v)"
      />
    </section>

    <hr />
    <label class="form-label small fw-semibold mb-1" for="vb-pick">{{
      t('repack.processing')
    }}</label>
    <ProcessingPicker
      v-model="choice"
      :info="info.data.value"
      :manga="versions.data.value?.effective"
      :manga-profile="mangaProfileName(versions.data.value)"
      :memory="memory"
      no-format
      id-prefix="vb"
    />
    <div v-if="steps" class="form-check small mt-1">
      <input
        id="vb-covers"
        v-model="processCovers"
        class="form-check-input"
        type="checkbox"
        data-test="builder-process-covers"
      />
      <label class="form-check-label" for="vb-covers">{{ t('volumes.make.process_covers') }}</label>
    </div>
    <hr />
    <NameTemplate
      class="mb-2"
      setting="download.volume.file_template"
      :label="t('names.volume_file')"
      :example="volume.file_name"
    />
    <VolumeFileFields v-model="file" id-prefix="vb" />
  </FormModal>
  <AddPageDialog
    :open="!!adding"
    :manga="manga"
    :title="t(adding?.path ? 'repack.add_page' : 'volumes.make.add_cover')"
    :max="adding?.path ? pages[adding.path]?.n : undefined"
    :volume="volume.number"
    @close="adding = undefined"
    @add="add"
  />
</template>

<style scoped>
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 0.25rem;
  font-size: 0.875em;
}
.covers {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(90px, 1fr));
  gap: 0.5rem;
}
.cover {
  position: relative;
}
.cover img {
  width: 100%;
  aspect-ratio: 2 / 3;
  object-fit: contain;
  background: var(--bs-tertiary-bg);
}
.num {
  position: absolute;
  bottom: 2px;
  right: 4px;
  font-size: 0.75rem;
  background: var(--bs-body-bg);
  padding: 0 0.25rem;
}
</style>

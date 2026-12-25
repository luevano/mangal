<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { Manga, VolumeFrom, VolumeList, VolumeSource } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import ExpandLine from '@/components/ExpandLine.vue'
import ModalShell from '@/components/ModalShell.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import NoteBox from '@/components/NoteBox.vue'
import ProviderName from '@/components/ProviderName.vue'
import SectionHead from '@/components/SectionHead.vue'
import { num } from '@/composables/format'
import { numberRanges } from '@/composables/leftOut'
import { useAction } from '@/composables/useAction'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()

// where a manga's volumes come from: its own providers, asked at once, and any manga found in
// the providers' search, each with what it knows (volumes, how many of the library's chapters,
// covers) to compare before one is used. What was set by hand stays
const props = defineProps<{ open: boolean; manga: number; title: string; list?: VolumeList }>()
const emit = defineEmits<{ close: []; used: [list: VolumeList] }>()
const action = useAction()
const providers = useProviders()
void providers.load()
interface Candidate {
  from: VolumeFrom
  // the search's title, none for its own or the one picked before
  title?: string
  own?: boolean
  source?: VolumeSource
  error?: string
}
const candidates = reactive(new Map<string, Candidate>())
const keyOf = (f: VolumeFrom) => `${f.provider}/${f.id}`
// its files follow the volumes on their own
const auto = computed(() => {
  const l = props.list?.layout?.kind ? props.list.layout : props.list?.default
  return !!l?.auto && l.kind !== 'none'
})
const inUse = computed(() => props.list?.from && keyOf(props.list.from))
const searched = computed(() =>
  [...candidates.entries()].filter(([, c]) => c.title !== undefined).map(([key]) => key)
)
// the language the volume covers are got in, "" for the site's default
const locale = ref('')
const locales = computed(() =>
  [
    ...new Set([
      ...(locale.value ? [locale.value] : []),
      ...[...candidates.values()].flatMap((c) => c.source?.locales ?? [])
    ])
  ].sort()
)
const params = computed(() => ({ params: { path: { id: props.manga } } }))

async function add(from: VolumeFrom, title?: string, own = false) {
  candidates.set(keyOf(from), { from, title, own })
  const c = candidates.get(keyOf(from))!
  try {
    c.source = await ok(
      client.POST('/v1/library/mangas/{id}/volumes/source', { ...params.value, body: from })
    )
  } catch (e) {
    c.error = errorMessage(e)
  }
}
function toggle(provider: string, m: Manga) {
  const from = { provider, id: m.id }
  if (candidates.get(keyOf(from))?.title !== undefined) candidates.delete(keyOf(from))
  else if (!candidates.has(keyOf(from))) void add(from, m.title)
}
watch(
  () => props.open,
  (open) => {
    candidates.clear()
    if (!open) return
    locale.value = props.list?.from?.locale ?? ''
    for (const s of props.list?.sources ?? []) void add(s, undefined, true)
    const from = props.list?.from
    if (from?.provider && !candidates.has(keyOf(from))) void add(from)
  },
  { immediate: true }
)
async function use(c: Candidate) {
  const r = await action.run(
    () =>
      ok(
        client.POST('/v1/library/mangas/{id}/volumes/lookup', {
          ...params.value,
          body: { ...c.from, locale: locale.value || undefined }
        })
      ),
    (r) =>
      t(
        'volumes.lookup.found',
        { n: r.found, provider: providers.name(r.used?.provider ?? '') },
        r.found
      ) +
      (r.covers ? `, ${t('covers.new_n', { n: r.covers }, r.covers)}` : '') +
      (r.covers_other
        ? `. ${t('volumes.covers_other', { n: r.covers_other, language: locale.value }, r.covers_other)}`
        : '') +
      (r.job ? `. ${t('volumes.lookup.updating')}` : '')
  )
  if (r) emit('used', r)
}
</script>

<template>
  <ModalShell
    :title="t('volumes.lookup.title', { title })"
    :open="open"
    size="large"
    tall
    :busy="action.busy.value"
    data-test="lookup-dialog"
    @close="emit('close')"
  >
    <p class="small text-secondary mb-2">
      {{ t(auto ? 'volumes.lookup.help_auto' : 'volumes.lookup.help') }}
    </p>
    <NoteBox v-if="auto" class="mb-2" data-test="lookup-auto">{{
      t('volumes.lookup.auto')
    }}</NoteBox>
    <label
      v-if="locales.length"
      class="d-inline-flex align-items-center gap-2 small mb-2"
      :title="t('volumes.lookup.language_tip')"
    >
      {{ t('volumes.lookup.language') }}
      <select v-model="locale" class="form-select form-select-sm w-auto" data-test="cover-language">
        <option value="">{{ t('volumes.lookup.language_default') }}</option>
        <option v-for="l in locales" :key="l" :value="l">{{ l }}</option>
      </select>
    </label>
    <ul class="list-group mb-1">
      <li v-if="!candidates.size" class="list-group-item px-2 py-1 small text-secondary">
        {{ t('volumes.lookup.no_own') }}
      </li>
      <li
        v-for="[key, c] in candidates"
        :key="key"
        class="list-group-item px-2 py-1"
        data-test="volume-source"
      >
        <ExpandLine>
          <template #head>
            <ProviderName :id="c.from.provider!" />
            <span class="small text-secondary text-truncate">{{
              c.title ?? t(c.own ? 'volumes.lookup.own' : 'volumes.lookup.before')
            }}</span>
            <span v-if="key === inUse" class="badge text-bg-primary">{{ t('covers.in_use') }}</span>
            <span v-if="c.error" class="small text-danger">{{ c.error }}</span>
            <span
              v-else-if="!c.source"
              class="spinner-border spinner-border-sm text-secondary"
              :aria-label="t('common.loading')"
            />
            <span v-else-if="!c.source.volumes.length" class="badge text-bg-warning">{{
              t('volumes.lookup.none')
            }}</span>
            <template v-else>
              <span class="badge text-bg-secondary">{{
                t(
                  'volumes.lookup.volumes_n',
                  { n: c.source.volumes.length },
                  c.source.volumes.length
                )
              }}</span>
              <span
                class="badge"
                :class="
                  c.source.matched === c.source.downloaded ? 'text-bg-success' : 'text-bg-warning'
                "
                :title="t('volumes.lookup.matched_tip')"
                >{{
                  t('volumes.lookup.matched', {
                    n: c.source.matched,
                    all: c.source.downloaded
                  })
                }}</span
              >
              <span v-if="c.source.covers" class="badge text-bg-light border">{{
                t('volumes.lookup.covers_n', { n: c.source.covers }, c.source.covers)
              }}</span>
              <button
                type="button"
                class="btn btn-sm btn-primary py-0 ms-auto"
                :disabled="action.busy.value"
                data-test="use-source"
                @click="use(c)"
              >
                {{ t('volumes.lookup.use') }}
              </button>
            </template>
          </template>
          <div v-if="c.source" class="d-flex flex-wrap gap-2 small source-volumes">
            <div
              v-for="v in c.source.volumes"
              :key="v.number"
              class="source-volume"
              :class="{ 'opacity-50': !v.downloaded }"
              data-test="source-volume"
            >
              <CoverImg
                size="pick"
                :src="v.cover ? imageURL(v.by_locale?.[locale] ?? v.cover) : undefined"
              />
              <div class="fw-semibold">{{ t('volumes.volume', { n: num(v.number) }) }}</div>
              <div class="text-secondary">
                {{ t('volumes.chapters', { chapters: numberRanges(v.chapters) }) }}
              </div>
            </div>
          </div>
        </ExpandLine>
      </li>
    </ul>
    <SectionHead icon="bi-search" :title="t('volumes.lookup.elsewhere')" />
    <MultiSearch small :query="title" :picked="searched" @pick="toggle" />
  </ModalShell>
</template>

<style scoped>
.source-volumes {
  max-height: 40vh;
  overflow: auto;
}
.source-volume {
  width: 6.5rem;
}
</style>

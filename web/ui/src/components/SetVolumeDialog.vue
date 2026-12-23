<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { VolumeChapterRef, VolumeList, VolumeTagPlan } from '@/api/schemas'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { num } from '@/composables/format'
import { numberRanges } from '@/composables/leftOut'
import { useAction } from '@/composables/useAction'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()

// the volume of the ticked chapters, by hand: a number, none, or whatever a lookup or their
// download says again. What changes shows before it's set, with the chapters that belong with
// them by the last lookup (put in too) and those not downloaded. No file moves
const props = defineProps<{
  open: boolean
  manga: number
  chapters: VolumeChapterRef[]
  now?: number
  canDownload?: boolean
}>()
// download: the chapters to get, once set; lookup: the volumes were never looked up
const emit = defineEmits<{
  close: []
  saved: [list: VolumeList]
  download: [numbers: number[]]
  lookup: []
}>()
const action = useAction()
const providers = useProviders()
void providers.load()
const how = ref('volume')
const volume = ref<number | ''>('')
// the chapters put in with the ticked ones
const more = ref<VolumeChapterRef[]>([])
const plan = ref<VolumeTagPlan>()
const error = ref('')

const choices = computed(() => [
  { value: 'volume', label: t('volumes.set.number') },
  { value: 'none', label: t('volumes.set.none') },
  { value: 'auto', label: t('volumes.set.auto'), help: t('volumes.set.auto_help') }
])
const chapters = computed(() => [...props.chapters, ...more.value])
const ready = computed(() => how.value !== 'volume' || Number(volume.value) > 0)
const request = computed(() => ({
  params: { path: { id: props.manga } },
  body: {
    chapters: chapters.value,
    volume: how.value === 'auto' ? undefined : how.value === 'none' ? 0 : Number(volume.value)
  }
}))
watch(
  () => props.open,
  (open) => {
    how.value = 'volume'
    more.value = []
    if (open) volume.value = props.now || ''
  },
  { immediate: true }
)
watch([how, volume], () => (more.value = []))
// planned again as the form changes; an answer to an older one is nobody's
let round = 0
watch(
  [() => props.open, request],
  async () => {
    const mine = ++round
    error.value = ''
    if (!props.open || !ready.value || !props.chapters.length) {
      plan.value = undefined
      return
    }
    try {
      const p = await ok(client.POST('/v1/library/mangas/{id}/volumes/tag/plan', request.value))
      if (mine === round) plan.value = p
    } catch (e) {
      if (mine !== round) return
      plan.value = undefined
      error.value = errorMessage(e)
    }
  },
  { immediate: true, deep: true }
)

const volumeName = (n: number) =>
  n ? t('volumes.volume', { n: num(n) }) : t('volumes.set.in_none')
const ranges = (list: VolumeChapterRef[]) => numberRanges(list.map((c) => c.number))
// the changes, a line for the chapters going from and to the same volume
const lines = computed(() => {
  const groups = new Map<string, { from: number; to: number; source: string; n: number[] }>()
  for (const c of plan.value?.changes ?? []) {
    const key = `${c.from}/${c.to}/${c.source}`
    const g = groups.get(key) ?? { from: c.from, to: c.to, source: c.source ?? '', n: [] }
    g.n.push(c.number)
    groups.set(key, g)
  }
  return [...groups.values()]
})

async function save(download = false) {
  const missing = plan.value?.missing.map((c) => c.number) ?? []
  const list = await action.run(
    () => ok(client.POST('/v1/library/mangas/{id}/volumes/tag', request.value)),
    t('volumes.set.saved')
  )
  if (!list) return
  emit('saved', list)
  if (download) emit('download', missing)
}
</script>

<template>
  <FormModal
    :title="
      t(
        'volumes.set.title',
        { chapters: numberRanges(props.chapters.map((c) => c.number)) },
        props.chapters.length
      )
    "
    :open="open"
    :submit-text="t('plan.verb.set')"
    :disabled="!plan"
    :busy="action.busy.value"
    data-test="set-volume"
    @close="emit('close')"
    @submit="save()"
  >
    <ChoiceBoxes v-model="how" :choices="choices" test="set-volume-how" />
    <UnfoldBox :open="how === 'volume'">
      <input
        v-model="volume"
        type="number"
        min="0.1"
        step="any"
        class="form-control form-control-sm mt-2"
        :aria-label="t('volumes.set.number')"
        :placeholder="t('volumes.set.placeholder')"
        data-test="set-volume-number"
      />
    </UnfoldBox>
    <LoadState :error="error" />
    <div v-if="plan" class="mt-3 small" data-test="set-volume-plan">
      <div class="fw-semibold mb-1">{{ t('volumes.set.changes') }}</div>
      <ul v-if="lines.length" class="list-group mb-2">
        <li
          v-for="l in lines"
          :key="`${l.from}/${l.to}/${l.source}`"
          class="list-group-item px-2 py-1 d-flex flex-wrap gap-2 align-items-center"
          data-test="set-volume-change"
        >
          <span>{{ t('volumes.chapters', { chapters: numberRanges(l.n) }) }}</span>
          <span class="text-secondary">{{ volumeName(l.from) }}</span>
          <i class="bi bi-arrow-right text-secondary" />
          <span class="fw-semibold">{{ volumeName(l.to) }}</span>
          <span v-if="how === 'auto'" class="badge text-bg-light border ms-auto">{{
            l.source ? providers.name(l.source) : t('volumes.set.by_download')
          }}</span>
        </li>
      </ul>
      <div v-if="plan.same" class="text-secondary mb-2" data-test="set-volume-same">
        {{ t('volumes.set.same', { n: plan.same }, plan.same) }}
      </div>
      <div v-if="plan.unknown.length" class="alert alert-warning py-1 px-2 mb-2">
        {{ t('volumes.set.unknown', { chapters: ranges(plan.unknown) }, plan.unknown.length) }}
      </div>
      <div
        v-if="plan.together.length"
        class="alert alert-warning py-1 px-2 mb-2 d-flex flex-wrap gap-2 align-items-center"
        data-test="set-volume-together"
      >
        <span>{{
          t('volumes.set.together', { chapters: ranges(plan.together) }, plan.together.length)
        }}</span>
        <button
          type="button"
          class="btn btn-sm btn-outline-primary py-0 ms-auto"
          data-test="set-volume-include"
          @click="more = [...more, ...plan.together]"
        >
          {{ t('volumes.set.include') }}
        </button>
      </div>
      <div
        v-if="plan.missing.length"
        class="alert alert-warning py-1 px-2 mb-2 d-flex flex-wrap gap-2 align-items-center"
        data-test="set-volume-missing"
      >
        <span>{{
          t('volumes.set.missing', { chapters: ranges(plan.missing) }, plan.missing.length)
        }}</span>
        <button
          v-if="canDownload && !plan.together.length"
          type="button"
          class="opens btn btn-sm btn-outline-primary py-0 ms-auto"
          :disabled="action.busy.value"
          data-test="set-volume-download"
          @click="
            plan.changes.length
              ? save(true)
              : emit(
                  'download',
                  plan.missing.map((c) => c.number)
                )
          "
        >
          {{ t(plan.changes.length ? 'volumes.set.set_download' : 'volumes.set.download') }}
        </button>
      </div>
      <div v-if="plan.files.length" class="alert alert-warning py-1 px-2 mb-2">
        {{ t('volumes.set.files', { volumes: numberRanges(plan.files) }, plan.files.length) }}
      </div>
      <div
        v-if="!plan.checked"
        class="d-flex flex-wrap gap-2 align-items-center text-secondary mb-2"
        data-test="set-volume-unchecked"
      >
        <span>{{ t('volumes.set.unchecked') }}</span>
        <button
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0"
          @click="emit('lookup')"
        >
          {{ t('volumes.lookup.button') }}
        </button>
      </div>
    </div>
    <div class="small text-secondary mt-2">{{ t('volumes.set.note') }}</div>
  </FormModal>
</template>

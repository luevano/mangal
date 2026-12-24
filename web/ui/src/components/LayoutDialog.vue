<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { Layout, VolumeList } from '@/api/schemas'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import HelpText from '@/components/HelpText.vue'
import ModalShell from '@/components/ModalShell.vue'
import NameTemplate from '@/components/NameTemplate.vue'
import NoteBox from '@/components/NoteBox.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import VolumeFileFields from '@/components/VolumeFileFields.vue'
import SettingLink from '@/components/SettingLink.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { useAction } from '@/composables/useAction'
import { choiceOf, hasSteps, storedOf, type ProcessingChoice } from '@/composables/processing'
import { useLoad } from '@/composables/useLoad'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// how mangas' files are laid out by volume (MANGA-149): the default, or their own. Save keeps
// the setting (the next downloads follow it, when automatic); Plan applies it to the files there
// now, whatever they are. list: the one manga's volumes; several mangas have no current one
const props = defineProps<{
  open: boolean
  mangas: number[]
  title: string
  list?: VolumeList
}>()
const emit = defineEmits<{ close: []; saved: [list: VolumeList] }>()
const st = useStatus()
const action = useAction()

const kind = ref('default')
const file = ref({ format: 'CBZ', pack: false, cover_file: true })
const choice = ref<ProcessingChoice>({ pick: 'none' })
const form = reactive({
  covers: 'main',
  process_covers: false,
  auto: true,
  incomplete: false
})
watch(
  () => props.open,
  (open) => {
    if (!open) return
    const l = props.list?.layout
    kind.value = l?.kind ?? (props.mangas.length > 1 ? 'files' : 'default')
    const from: Partial<Layout> = l ?? props.list?.default ?? { cover_file: true, auto: true }
    file.value = {
      format: from.format || 'CBZ',
      pack: !!from.pack,
      cover_file: !!from.cover_file
    }
    choice.value = from.process ? choiceOf(from.process) : { pick: 'none' }
    form.process_covers = !!from.process_covers
    form.covers = from.covers || 'main'
    form.auto = !!from.auto
    form.incomplete = false
  },
  { immediate: true }
)
const info = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)),
  [() => props.open]
)
const process = computed(() => {
  const p = storedOf(choice.value)
  return p?.profile || hasSteps(p) ? p! : undefined
})
const kinds = computed(() => [
  {
    value: 'default',
    label: props.list
      ? t('volumes.layout.default_is', {
          kind: t(`volumes.layout.kind.${props.list.default.kind}`)
        })
      : t('volumes.layout.default'),
    icon: 'bi-gear'
  },
  ...(
    [
      ['none', 'bi-dash-lg'],
      ['flat', 'bi-files'],
      ['folders', 'bi-folder2'],
      ['files', 'bi-book']
    ] as const
  ).map(([k, icon]) => ({
    value: k as string,
    label: t(`volumes.layout.kind.${k}`),
    help: t(`volumes.layout.help.${k}`),
    icon
  }))
])
const layout = computed<Layout | undefined>(() =>
  kind.value === 'default'
    ? undefined
    : {
        kind: kind.value,
        format: file.value.format,
        pack: kind.value === 'files' && file.value.pack,
        covers: form.covers,
        cover_file: file.value.cover_file,
        process: process.value,
        process_covers: (!!process.value && form.process_covers) || undefined,
        auto: form.auto,
        from: props.list?.from
      }
)
// what the default comes to
const effective = computed(() =>
  kind.value === 'default' ? (props.list?.default.kind ?? '') : kind.value
)
// a volume with chapters shows what the names come to
const named = computed(
  () => props.list?.volumes.find((v) => v.chapters.length) ?? props.list?.volumes[0]
)
const covered = computed(() => kind.value === 'folders' || kind.value === 'files')

async function save(): Promise<boolean> {
  const list = await action.run(async () => {
    let last: VolumeList | undefined
    for (const id of props.mangas)
      last = await ok(
        client.PUT('/v1/library/mangas/{id}/layout', {
          params: { path: { id } },
          body: { layout: layout.value }
        })
      )
    return last
  }, t('volumes.layout.saved'))
  if (list) emit('saved', list)
  return !!list
}
async function submit() {
  // the default again: forgotten first, then the files follow it
  if (!layout.value && !(await save())) return
  usePlan().open({
    close: () => emit('close'),
    title: t('volumes.layout.plan_title', { title: props.title }),
    verb: t('volumes.layout.verb'),
    run: change('POST', '/library/layout', {
      mangas: props.mangas,
      layout: layout.value,
      save: layout.value && true,
      incomplete: form.incomplete || undefined
    })
  })
}
</script>

<template>
  <ModalShell
    :title="t('volumes.layout.title', { title })"
    :open="open"
    size="medium"
    form
    :busy="action.busy.value"
    data-test="layout-dialog"
    @close="emit('close')"
    @submit="submit"
  >
    <HelpText class="mt-0 mb-2"
      >{{ t('volumes.layout.intro') }}
      <SettingLink setting="download.volume">{{
        t('volumes.layout.setting')
      }}</SettingLink></HelpText
    >
    <ChoiceBoxes v-model="kind" :choices="kinds" test="layout-kind" columns />
    <UnfoldBox :open="kind === 'files'">
      <div class="mt-3">
        <NameTemplate
          class="mb-2"
          setting="download.volume.file_template"
          :label="t('names.volume_files')"
          :example="named?.file_name"
        />
        <VolumeFileFields v-model="file" id-prefix="ly" />
        <label class="small me-2 mt-2" for="ly-covers">{{ t('volumes.layout.covers') }}</label>
        <select
          id="ly-covers"
          v-model="form.covers"
          class="form-select form-select-sm d-inline-block w-auto"
          data-test="layout-covers"
        >
          <option v-for="c in ['none', 'main', 'all']" :key="c" :value="c">
            {{ t(`volumes.layout.covers_${c}`) }}
          </option>
        </select>
        <div class="small mt-2 mb-1">{{ t('volumes.layout.process') }}</div>
        <ProcessingPicker
          v-model="choice"
          :info="info.data.value"
          :choices="['none', 'profile', 'custom']"
          no-format
          id-prefix="ly"
        />
        <div v-if="process" class="form-check small mt-1">
          <input
            id="ly-process-covers"
            v-model="form.process_covers"
            class="form-check-input"
            type="checkbox"
          />
          <label class="form-check-label" for="ly-process-covers">{{
            t('volumes.make.process_covers')
          }}</label>
        </div>
      </div>
    </UnfoldBox>
    <UnfoldBox :open="kind === 'folders'">
      <div class="mt-3 small">
        <NameTemplate
          class="mb-2"
          setting="download.volume.name_template"
          :label="t('names.volume_folders')"
          :example="named?.folder_name"
        />
        <div class="form-check">
          <input
            id="ly-cover-file"
            v-model="file.cover_file"
            class="form-check-input"
            type="checkbox"
          />
          <label class="form-check-label" for="ly-cover-file">{{
            t('volumes.layout.cover_folder')
          }}</label>
        </div>
      </div>
    </UnfoldBox>
    <UnfoldBox :open="kind !== 'default' && kind !== 'none'">
      <div class="small form-check">
        <input id="ly-auto" v-model="form.auto" class="form-check-input" type="checkbox" />
        <label class="form-check-label" for="ly-auto">{{ t('volumes.layout.auto') }}</label>
      </div>
    </UnfoldBox>
    <UnfoldBox :open="effective !== 'none' && effective !== 'flat'">
      <div class="small form-check">
        <input
          id="ly-incomplete"
          v-model="form.incomplete"
          class="form-check-input"
          type="checkbox"
          data-test="layout-incomplete"
        />
        <label class="form-check-label" for="ly-incomplete">{{
          t('volumes.layout.incomplete')
        }}</label>
      </div>
    </UnfoldBox>
    <UnfoldBox :open="covered">
      <NoteBox data-test="layout-warning">{{ t(`volumes.layout.warn.${kind}`) }}</NoteBox>
    </UnfoldBox>
    <template #footer="{ cancel }">
      <button type="button" class="btn btn-secondary" @click="emit('close')">{{ cancel }}</button>
      <button
        type="button"
        class="btn btn-outline-primary"
        :title="t('volumes.layout.save_tip')"
        :disabled="action.busy.value"
        data-test="layout-save"
        @click="save().then((done) => done && emit('close'))"
      >
        {{ t('volumes.layout.save_only') }}
      </button>
      <button
        v-if="st.allows('POST /v1/library/layout')"
        type="submit"
        class="btn btn-primary opens"
        :disabled="effective === 'none' || action.busy.value"
        data-test="form-submit"
      >
        {{ t('volumes.layout.plan') }}
      </button>
    </template>
  </ModalShell>
</template>

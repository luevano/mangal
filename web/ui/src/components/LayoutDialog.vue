<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { Layout, VolumeList } from '@/api/schemas'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import HelpText from '@/components/HelpText.vue'
import ModalShell from '@/components/ModalShell.vue'
import SettingLink from '@/components/SettingLink.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { useAction } from '@/composables/useAction'
import { num } from '@/composables/format'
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
  // only this volume is laid out now, as one file
  volume?: number
}>()
const emit = defineEmits<{ close: []; saved: [list: VolumeList] }>()
const st = useStatus()
const action = useAction()

const FORMATS = ['CBZ', 'ZIP', 'EPUB', 'PDF', 'TAR', 'TARGZ']
const kind = ref('default')
const form = reactive({
  format: 'CBZ',
  pack: false,
  covers: 'main',
  cover_file: true,
  auto: true,
  incomplete: false
})
watch(
  () => props.open,
  (open) => {
    if (!open) return
    const l = props.list?.layout
    kind.value =
      props.volume !== undefined
        ? 'files'
        : (l?.kind ?? (props.mangas.length > 1 ? 'files' : 'default'))
    const from: Partial<Layout> = l ?? props.list?.default ?? { cover_file: true, auto: true }
    form.format = from.format || 'CBZ'
    form.pack = !!from.pack
    form.covers = from.covers || 'main'
    form.cover_file = !!from.cover_file
    form.auto = !!from.auto
    form.incomplete = false
  },
  { immediate: true }
)
const packable = computed(() => form.format === 'CBZ' || form.format === 'ZIP')
watch(packable, (p) => p || (form.pack = false))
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
const keeps = computed(() => [
  { value: false, label: t('volumes.layout.keep'), help: t('volumes.layout.keep_help') },
  {
    value: true,
    label: t('volumes.layout.pack'),
    help: packable.value ? t('volumes.layout.pack_help') : t('volumes.layout.pack_formats'),
    disabled: !packable.value
  }
])
const layout = computed<Layout | undefined>(() =>
  kind.value === 'default'
    ? undefined
    : {
        kind: kind.value,
        format: form.format,
        pack: kind.value === 'files' && form.pack,
        covers: form.covers,
        cover_file: form.cover_file,
        auto: form.auto,
        from: props.list?.from
      }
)
// what the default comes to
const effective = computed(() =>
  kind.value === 'default' ? (props.list?.default.kind ?? '') : kind.value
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
      volumes: props.volume === undefined ? undefined : [props.volume],
      incomplete: form.incomplete || props.volume !== undefined || undefined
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
    <div v-if="volume !== undefined" class="small mb-2" data-test="layout-one">
      {{ t('volumes.layout.only', { n: num(volume) }) }}
    </div>
    <ChoiceBoxes v-else v-model="kind" :choices="kinds" test="layout-kind" columns />
    <UnfoldBox :open="kind === 'files'">
      <div class="mt-3">
        <label class="small me-2" for="ly-format">{{ t('volumes.layout.format') }}</label>
        <select
          id="ly-format"
          v-model="form.format"
          class="form-select form-select-sm d-inline-block w-auto mb-2"
          data-test="layout-format"
        >
          <option v-for="f in FORMATS" :key="f">{{ f }}</option>
        </select>
        <ChoiceBoxes v-model="form.pack" :choices="keeps" test="layout-pack" columns />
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
      </div>
    </UnfoldBox>
    <UnfoldBox :open="covered">
      <div class="mt-2 small">
        <div class="form-check">
          <input
            id="ly-cover-file"
            v-model="form.cover_file"
            class="form-check-input"
            type="checkbox"
          />
          <label class="form-check-label" for="ly-cover-file">{{
            t(kind === 'folders' ? 'volumes.layout.cover_folder' : 'volumes.layout.cover_file')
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
    <UnfoldBox :open="volume === undefined && effective !== 'none' && effective !== 'flat'">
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
      <div class="alert alert-warning py-1 px-2 small mt-2 mb-0" data-test="layout-warning">
        <i class="bi bi-exclamation-triangle me-1" />{{ t(`volumes.layout.warn.${kind}`) }}
      </div>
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

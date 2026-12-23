<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { errorMessage } from '@/api/errors'
import HelpText from '@/components/HelpText.vue'
import ModalShell from '@/components/ModalShell.vue'
import SettingLink from '@/components/SettingLink.vue'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import { useLoad } from '@/composables/useLoad'
import {
  choiceOf,
  hasSteps,
  requestOf,
  resolve,
  stepBadges,
  storedOf,
  type ProcessingChoice
} from '@/composables/processing'
import { useProfiles } from '@/stores/profiles'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

// a library manga's processing of new chapter downloads (MANGA-102, MANGA-52) and its
// "keep the unprocessed original"; once saved it offers to repack the chapters already
// there with the new steps (a choice, never by itself)
// paths are the chapters a save offers to process again; without them (a provider manga's
// page) the dialog asks the library for them
const props = defineProps<{ open: boolean; manga: number; title: string; paths?: string[] }>()
const emit = defineEmits<{ close: [] }>()

const info = useLoad(
  () => (props.open ? ok(client.GET('/v1/library/processing')) : Promise.resolve(undefined)),
  [() => props.open]
)
const chapters = useLoad(
  () =>
    props.open && !props.paths
      ? ok(
          client.GET('/v1/library/mangas/{id}/chapters', { params: { path: { id: props.manga } } })
        )
      : Promise.resolve(undefined),
  [() => props.open]
)
const allPaths = computed(
  () => props.paths ?? (chapters.data.value ?? []).map((c) => c.download.path)
)
const versions = useLoad(
  () =>
    props.open
      ? ok(
          client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: props.manga } } })
        )
      : Promise.resolve(undefined),
  [() => props.open]
)
const choice = ref<ProcessingChoice>({ pick: 'default' })
const keep = ref('')
const saved = ref(false)
const error = ref('')
watch(
  () => versions.data.value,
  (v) => {
    choice.value = choiceOf(v?.processing)
    keep.value = v?.keep_original ?? ''
  }
)
watch(
  () => props.open,
  () => {
    saved.value = false
    error.value = ''
  }
)
const keeps = computed(() =>
  keep.value ? keep.value === 'on' : !!versions.data.value?.keep_original_default
)
// what new chapters get now: its own steps, a profile's, else the server's
const profiles = useProfiles()
const sources = computed(() => ({ default: info.data.value?.default, profiles: profiles.list }))
const effective = computed(() => resolve(choice.value, sources.value))

async function save() {
  error.value = ''
  try {
    const id = { params: { path: { id: props.manga } } }
    const stored = storedOf(choice.value)
    await ok(
      client.PUT('/v1/library/mangas/{id}/versions/processing', {
        ...id,
        body: stored ? { processing: stored } : {}
      })
    )
    if (keep.value !== (versions.data.value?.keep_original ?? ''))
      await ok(
        client.PUT('/v1/library/mangas/{id}/versions/keep-original', {
          ...id,
          body: { keep: keep.value }
        })
      )
    if (!hasSteps(effective.value) || !allPaths.value.length) emit('close')
    else saved.value = true
  } catch (e) {
    error.value = errorMessage(e)
  }
}
function repack() {
  const body = {
    chapters: allPaths.value.map((path) => ({ path })),
    ...requestOf(choice.value, sources.value)
  }
  usePlan().open({
    close: () => emit('close'),
    title: t('processing.dialog.repack_title', { title: props.title }),
    verb: t('plan.verb.repack'),
    run: change('POST', `/library/mangas/${props.manga}/repack`, body)
  })
}
</script>

<template>
  <ModalShell
    :title="t('processing.dialog.title', { title })"
    :open="open"
    size="medium"
    form
    data-test="processing-dialog"
    @close="emit('close')"
    @submit="save"
  >
    <template v-if="!saved">
      <HelpText class="mt-0 mb-2"
        >{{ t('processing.dialog.intro') }}
        <SettingLink setting="download.process">{{
          t('processing.dialog.server_default')
        }}</SettingLink></HelpText
      >
      <ProcessingPicker
        v-model="choice"
        :info="info.data.value"
        :choices="['none', 'default', 'profile', 'custom']"
        id-prefix="pd"
      />
      <hr />
      <label class="small me-2" for="pd-keep">{{ t('processing.dialog.keep_original') }}</label>
      <select
        id="pd-keep"
        v-model="keep"
        class="form-select form-select-sm d-inline-block w-auto"
        data-test="processing-keep"
      >
        <option value="">
          {{
            t('processing.dialog.keep_default', {
              keep: versions.data.value?.keep_original_default
                ? t('processing.dialog.keep')
                : t('processing.dialog.dont_keep')
            })
          }}
        </option>
        <option value="on">{{ t('processing.dialog.keep_on') }}</option>
        <option value="off">{{ t('processing.dialog.keep_off') }}</option>
      </select>
      <div v-if="keeps" class="small text-warning mt-1" data-test="processing-disk-warning">
        <i class="bi bi-exclamation-triangle" /> {{ t('processing.dialog.disk_warning') }}
      </div>
      <HelpText v-else>{{ t('processing.dialog.trash_note') }}</HelpText>
      <div v-if="error" class="text-danger small mt-2">{{ error }}</div>
    </template>
    <template v-else>
      <div class="mb-2" data-test="processing-offer">
        {{ t('processing.dialog.saved_offer', { n: allPaths.length }) }}
        <div class="d-flex flex-wrap gap-1 mt-1">
          <span v-for="b in stepBadges(effective)" :key="b" class="badge text-bg-secondary">{{
            b
          }}</span>
        </div>
      </div>
      <div class="d-flex gap-2">
        <button
          type="button"
          class="btn btn-primary btn-sm opens"
          data-test="processing-repack"
          @click="repack"
        >
          {{ t('processing.dialog.repack_them') }}
        </button>
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="emit('close')">
          {{ t('processing.dialog.not_now') }}
        </button>
      </div>
    </template>
    <template v-if="!saved" #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button type="submit" class="btn btn-primary" data-test="form-submit">
        {{ t('plan.verb.save') }}
      </button>
    </template>
  </ModalShell>
</template>

<script setup lang="ts">
import HelpText from '@/components/HelpText.vue'
import { computed, reactive, watch as whenChanged } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import type { HoldRequest, HoldResult } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import { useAction } from '@/composables/useAction'

// the hold marks of a watch (its library manga) or a library manga (and its watches)
const props = defineProps<{
  open: boolean
  title: string
  watch?: number
  manga?: number
  // its marks now: hold (hiatus, ended), provider when it needs another provider
  hold?: string
  provider?: boolean
  // AniList's publication status, the last check's coverage: the suggested mark
  status?: string
  coverage?: string
}>()
const emit = defineEmits<{ close: []; done: [] }>()
const action = useAction()
const { t } = useI18n()

const suggested = computed(() => {
  if (props.coverage && !props.provider) return { mark: 'provider', why: props.coverage }
  if (props.hold) return undefined
  if (props.status === 'hiatus') return { mark: 'hiatus', why: t('library.hold.hiatus_on_anilist') }
  if (props.status === 'finished' || props.status === 'cancelled')
    return { mark: 'ended', why: t('library.hold.status_on_anilist', { status: props.status }) }
  return undefined
})

const form = reactive<{ mark: HoldRequest['mark']; reason: string; noCheck: boolean }>({
  mark: 'hiatus',
  reason: '',
  noCheck: false
})
whenChanged(
  () => props.open,
  (open) => {
    if (!open) return
    form.mark =
      (suggested.value?.mark as HoldRequest['mark']) ??
      (props.hold || props.provider ? '' : 'hiatus')
    form.reason = suggested.value?.mark === 'provider' ? (props.coverage ?? '') : ''
    form.noCheck = false
  }
)

const labels = computed<Record<string, string>>(() => ({
  hiatus: t('library.hold.mark.hiatus'),
  ended: t('library.hold.mark.ended'),
  provider: t('library.hold.mark.provider'),
  '': t('library.hold.mark.clear')
}))

function submit() {
  emit('close')
  const body: HoldRequest = { mark: form.mark }
  if (form.mark === 'provider' && form.reason) body.reason = form.reason
  if (form.noCheck) body.no_check = true
  const run = props.watch
    ? () =>
        ok(client.POST('/v1/watches/{id}/hold', { params: { path: { id: props.watch! } }, body }))
    : () =>
        ok(
          client.POST('/v1/library/mangas/{id}/hold', {
            params: { path: { id: props.manga! } },
            body
          })
        )
  action
    .run(run, (r) => {
      const res = r as HoldResult
      const args = {
        title: props.title,
        mark: labels.value[form.mark ?? '']?.toLowerCase() ?? '',
        n: res.check?.new_chapters ?? 0,
        error: res.check_error ?? ''
      }
      const key = res.check?.new_chapters
        ? res.check_error
          ? 'done_new_failed'
          : 'done_new'
        : res.check_error
          ? 'done_failed'
          : 'done'
      return t(`library.hold.${key}`, args)
    })
    .then(() => emit('done'))
}
</script>

<template>
  <FormModal
    :title="t('library.hold.title', { title })"
    :open="open"
    :submit-text="t('library.action.hold')"
    @close="emit('close')"
    @submit="submit"
  >
    <i18n-t
      v-if="suggested"
      keypath="library.hold.suggested"
      tag="p"
      scope="global"
      class="small"
      data-test="hold-suggested"
      ><template #mark
        ><strong>{{ labels[suggested.mark] }}</strong></template
      ><template #why>{{ suggested.why }}</template></i18n-t
    >
    <div v-for="(label, mark) in labels" :key="mark" class="form-check">
      <input
        :id="`hold-${mark}`"
        v-model="form.mark"
        class="form-check-input"
        type="radio"
        :value="mark"
        :disabled="mark === '' && !hold && !provider"
      />
      <label class="form-check-label" :for="`hold-${mark}`">{{ label }}</label>
    </div>
    <input
      v-if="form.mark === 'provider'"
      v-model.trim="form.reason"
      class="form-control form-control-sm mt-2"
      :placeholder="t('library.hold.reason_placeholder')"
    />
    <div v-if="form.mark === 'hiatus' || form.mark === 'ended'" class="form-check form-switch mt-2">
      <input
        id="hold-nocheck"
        v-model="form.noCheck"
        class="form-check-input"
        type="checkbox"
        role="switch"
      />
      <label class="form-check-label" for="hold-nocheck">{{ t('library.hold.no_check') }}</label>
      <HelpText>{{ t('library.hold.no_check_help') }}</HelpText>
    </div>
    <HelpText>{{ t('library.hold.help') }}</HelpText>
  </FormModal>
</template>

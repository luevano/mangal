<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, reactive, ref, useId, watch as whenChanged } from 'vue'
import { RouterLink } from 'vue-router'
import { change } from '@/api/changes'
import client, { ok } from '@/api/client'
import LeftOutNote from '@/components/LeftOutNote.vue'
import FormModal from '@/components/FormModal.vue'
import LoadState from '@/components/LoadState.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import PickBox from '@/components/PickBox.vue'
import SiteText from '@/components/SiteText.vue'
import { chaptersLabel, num } from '@/composables/format'
import { numberRanges } from '@/composables/leftOut'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()

// links chapters of a library manga to the manga they came from on their provider (mangal
// library origin), nothing else of it changes: the paths (the ticked ones), else every
// chapter from the provider not linked, or with path (a chapter's info) only that one. The
// manga is looked up where the site can tell (library ids), picked from a search of the
// title, run when it opens, or typed as an id.
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  provider: string
  path?: string
  paths?: string[]
  leftOut?: string
}>()
const emit = defineEmits<{ close: [] }>()
const plan = usePlan()
const st = useStatus()
const providers = useProviders()
const name = computed(() => providers.name(props.provider))
const group = useId()

const form = reactive({ manga_id: '', picked: '' })
const only = ref(false)

const loaded = useLoad(async () => {
  if (!props.open) return undefined
  const [chapters, ids] = await Promise.all([
    ok(client.GET('/v1/library/mangas/{id}/chapters', { params: { path: { id: props.manga } } })),
    st.allows('POST /v1/library/ids')
      ? ok(
          client.GET('/v1/library/ids', {
            params: { query: { manga: props.manga, provider: [props.provider] } }
          })
        )
      : undefined
  ])
  const list = chapters.map((c) => c.download)
  // changing one chapter's link starts with that one alone
  const from = list.find((d) => d.path === props.path)
  only.value = !!from && !from.unlinked
  return { chapters: list, lookup: ids?.providers[0] }
}, [() => props.open])
const own = computed(
  () => loaded.data.value?.chapters.filter((d) => d.provider === props.provider) ?? []
)
const one = computed(() => own.value.find((d) => d.path === props.path))
// a linked chapter (changing its link) goes with those of the same manga
const same = computed(() => !!one.value && !one.value.unlinked)
const all = computed(() =>
  own.value.filter((d) =>
    same.value ? !d.unlinked && d.manga_id === one.value!.manga_id : d.unlinked
  )
)
const chosen = computed(() => {
  if (props.paths) return own.value.filter((d) => props.paths!.includes(d.path))
  return only.value && one.value ? [one.value] : all.value
})
const ranges = (list: { chapter: number }[]) => numberRanges(list.map((d) => d.chapter))
const chapters = computed(() => chaptersLabel(ranges(chosen.value)))
// the site's own answer is for every chapter without an id, not for some
const lookup = computed(() =>
  props.paths || same.value || only.value ? undefined : loaded.data.value?.lookup
)
whenChanged(
  () => props.open,
  () => Object.assign(form, { manga_id: '', picked: '' })
)
const page = computed(() => ({
  name: 'provider-manga',
  params: { provider: props.provider, manga: form.manga_id }
}))

function submit() {
  const body: Record<string, unknown> = { provider: props.provider, manga_id: form.manga_id }
  // a picked manga isn't asked of the site again
  if (form.picked) body.title = form.picked
  body.paths = chosen.value.map((d) => d.path)
  plan.open({
    close: () => emit('close'),
    title: t('library.origin.set_title', {
      provider: name.value,
      chapters: chapters.value,
      title: props.title
    }),
    verb: t('plan.verb.link'),
    run: change('POST', `/library/mangas/${props.manga}/origin`, body)
  })
}

function lookUp() {
  plan.open({
    close: () => emit('close'),
    title: t('library.origin.look_up_title', { provider: name.value, title: props.title }),
    verb: t('plan.verb.look_up'),
    run: change('POST', '/library/ids', { manga: props.manga, providers: [props.provider] })
  })
}
</script>

<template>
  <FormModal
    :title="t('library.origin.title', { title })"
    :open="open"
    :submit-text="t('library.plan_submit')"
    :disabled="!form.manga_id || !chosen.length"
    size="large"
    tall
    @close="emit('close')"
    @submit="submit"
  >
    <LoadState :loading="loaded.loading.value && !loaded.data.value" :error="loaded.error.value" />
    <LeftOutNote :text="leftOut" />
    <p v-if="loaded.data.value && !chosen.length" class="text-secondary" data-test="origin-none">
      {{ t('library.origin.none', { provider: name }) }}
    </p>
    <template v-else-if="loaded.data.value">
      <div
        v-if="one && all.length > 1"
        class="d-flex flex-wrap gap-1 mb-2 small"
        role="radiogroup"
        :aria-label="t('library.origin.which')"
      >
        <PickBox :group="group" :checked="!only" data-test="origin-all" @pick="only = false">{{
          t(same ? 'library.origin.same' : 'library.origin.every', {
            provider: name,
            ranges: ranges(all)
          })
        }}</PickBox>
        <PickBox :group="group" :checked="only" data-test="origin-one" @pick="only = true">{{
          t('library.origin.only', { n: num(one.chapter) })
        }}</PickBox>
      </div>
      <p v-else class="fw-semibold mb-1" data-test="origin-chapters">
        <SiteText :text="`${name}: ${chapters}`" />
      </p>
      <p class="small text-secondary mb-2">
        <SiteText :text="t('library.origin.help', { provider: name })" />
      </p>
      <p v-if="lookup" class="small mb-2 d-flex flex-wrap gap-2 align-items-center">
        <span v-if="lookup.cant_look_up" class="text-secondary" data-test="origin-cant">{{
          t('library.origin.cant', { provider: name })
        }}</span>
        <template v-else>
          <button
            type="button"
            class="opens btn btn-sm btn-outline-primary"
            :title="t('library.origin.look_up_tip', { provider: name })"
            data-test="origin-look-up"
            @click="lookUp"
          >
            {{ t('library.origin.look_up') }}
          </button>
          <span class="text-secondary">{{ t('library.origin.or_pick') }}</span>
        </template>
      </p>
      <MultiSearch
        :query="title"
        :only="provider"
        :picked="`${provider}/${form.manga_id}`"
        @pick="(_p, m) => Object.assign(form, { manga_id: m.id, picked: m.title })"
      >
        <template #between>
          <p class="small mb-2 d-flex flex-wrap gap-2 align-items-center" data-test="origin-picked">
            <template v-if="form.manga_id"
              ><span class="text-secondary">{{ t('library.origin.picked') }}</span>
              <span class="fw-semibold">{{ form.picked || form.manga_id }}</span>
              <RouterLink
                class="btn btn-sm btn-outline-secondary py-0"
                :to="page"
                target="_blank"
                data-test="origin-page"
                >{{ t('chapter.info.manga_page')
                }}<i class="bi bi-box-arrow-up-right ms-1" /></RouterLink
            ></template>
            <i18n-t
              v-else
              keypath="library.origin.pick_hint"
              tag="span"
              scope="global"
              class="text-secondary"
              ><template #icon><i class="bi bi-box-arrow-up-right" /></template
            ></i18n-t>
          </p>
        </template>
      </MultiSearch>
      <label class="form-label small mb-0" :for="`${group}-id`">{{
        t('library.origin.manga_id')
      }}</label>
      <input
        :id="`${group}-id`"
        v-model.trim="form.manga_id"
        class="form-control form-control-sm mb-2"
        :placeholder="t('library.origin.id_placeholder')"
        data-test="origin-id"
        @input="form.picked = ''"
      />
    </template>
  </FormModal>
</template>

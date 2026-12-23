<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import type { ChapterSource, VolumeChapterRef } from '@/api/schemas'
import DropMenu from '@/components/DropMenu.vue'
import ProviderName from '@/components/ProviderName.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { numberRanges } from '@/composables/leftOut'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()
const providers = useProviders()

// downloads missing chapters, saying from which provider: a button named after the default
// one, with a menu of the others when there's more than one (inline: a button each). Who has
// what and the default are the server's; sites not listed yet are asked when the choice opens
const props = defineProps<{
  manga: number
  refs: VolumeChapterRef[]
  // the button's own words; without them an icon button
  label?: string
  title?: string
  busy?: boolean
  disabled?: boolean
  inline?: boolean
  // the menu offers another provider too, picked in a dialog of the page's
  other?: boolean
  test?: string
}>()
// from: absent for the manga's own provider
const emit = defineEmits<{ get: [from?: ChapterSource]; other: [] }>()

const sources = ref<ChapterSource[]>()
const checking = ref(false)
let round = 0
async function load(check: boolean) {
  const mine = ++round
  checking.value = check
  try {
    const r = await ok(
      client.POST('/v1/library/mangas/{id}/volumes/sources', {
        params: { path: { id: props.manga } },
        body: { chapters: props.refs, check }
      })
    )
    if (mine === round) sources.value = r.sources
  } catch {
    // the button still downloads from the manga's provider
  } finally {
    if (mine === round) checking.value = false
  }
}
watch(
  () => `${props.manga}/${JSON.stringify(props.refs)}`,
  () => {
    sources.value = undefined
    void load(!!props.inline)
  },
  { immediate: true }
)

const def = computed(() => sources.value?.find((s) => s.default))
const several = computed(() => (sources.value?.length ?? 0) > 1)
const choices = computed(() => several.value || props.other)
const unchecked = computed(() => !!sources.value?.some((s) => s.reason === 'unchecked'))
const none = (s: ChapterSource) => !!s.checked && !s.have.length
const off = (s: ChapterSource) => none(s) || s.reason === 'disabled'
const numbers = (list: VolumeChapterRef[]) => numberRanges(list.map((c) => c.number))
// the asked chapters it doesn't have
const lacks = (s: ChapterSource) =>
  props.refs.filter((r) => !s.have.some((h) => h.number === r.number && h.apart === r.apart))
function why(s: ChapterSource) {
  // the server's reason is of the last it lacks
  const chapters = numbers(lacks(s))
  switch (s.reason) {
    case 'unchecked':
      return t('volumes.from.unchecked')
    case 'disabled':
      return t('volumes.from.disabled')
    case 'error':
      return t('volumes.from.error', { why: s.error })
    case 'unavailable':
      return t('volumes.from.unavailable', { chapters, why: s.error })
    case 'not_listed':
      return t('volumes.from.not_listed', { chapters }, lacks(s).length)
    case 'other_language':
      return t('volumes.from.other_language', { chapters }, lacks(s).length)
    default:
      return ''
  }
}
const count = (s: ChapterSource) =>
  s.asked > 1 && s.checked ? t('volumes.from.count', { have: s.have.length, of: s.asked }) : ''
const pick = (s?: ChapterSource) => emit('get', s && !s.current ? s : undefined)

const menu = useTemplateRef<InstanceType<typeof DropMenu>>('menu')
async function main() {
  // not all listed yet: if asking them changes the provider, show the choice instead
  if (several.value && unchecked.value) {
    const named = def.value?.provider
    await load(true)
    if (def.value?.provider !== named) return menu.value?.open()
  }
  // none of them has it: what can be done is in the menu
  if (def.value && off(def.value)) return menu.value?.open()
  pick(def.value)
}
// why it can't be got from it, else where from
const tip = computed(() =>
  !def.value
    ? props.title
    : (off(def.value) && why(def.value)) ||
      t('volumes.from.get_from', { provider: providers.name(def.value.provider) })
)
</script>

<template>
  <div v-if="inline && sources?.length" class="d-flex flex-wrap align-items-center gap-2">
    <span v-for="s in sources" :key="s.provider" class="d-inline-flex align-items-center gap-1">
      <button
        type="button"
        class="btn btn-sm py-0"
        :class="s.default && !off(s) ? 'btn-primary' : 'btn-outline-secondary'"
        :disabled="disabled || checking || off(s)"
        :title="why(s) || t('volumes.from.get_from', { provider: providers.name(s.provider) })"
        data-test="get-from"
        @click="pick(s)"
      >
        <i class="bi bi-download me-1" />{{ label }} <ProviderName :id="s.provider" />
        <span v-if="count(s)">: {{ count(s) }}</span>
      </button>
      <span v-if="why(s) && !checking" class="text-secondary">{{ why(s) }}</span>
    </span>
    <span v-if="checking" class="text-secondary">{{ t('volumes.from.checking') }}</span>
  </div>
  <div v-else class="d-inline-flex align-items-stretch">
    <button
      type="button"
      class="btn btn-sm btn-outline-primary py-0 text-nowrap"
      :class="{ 'rounded-end-0': choices }"
      :title="tip"
      :aria-label="label ? undefined : tip"
      :disabled="disabled || busy || checking || (!!def && off(def) && !choices)"
      :data-test="test"
      @click.stop="main"
    >
      <span v-if="busy || checking" class="spinner-border spinner-border-sm me-1" />
      <i v-else class="bi bi-download me-1" />{{ label }}
      <template v-if="def">
        <ProviderName v-if="label" :id="def.provider" class="ms-1" />
        <SiteIcon v-else :provider="def.provider" />
      </template>
    </button>
    <DropMenu
      v-if="choices"
      ref="menu"
      align="end"
      menu-class="get-from-menu p-2"
      toggle-class="btn btn-sm btn-outline-primary py-0 rounded-start-0 border-start-0 h-100"
      :toggle-label="t('volumes.from.choose')"
      :title="t('volumes.from.choose')"
      toggle-test="choose-source"
      @click.stop
      @opened="unchecked && load(true)"
    >
      <div class="vstack gap-1">
        <button
          v-for="s in sources"
          :key="s.provider"
          type="button"
          class="dropdown-item border rounded small"
          :class="{ 'border-primary': s.default && !off(s) }"
          :disabled="disabled || busy || checking || off(s)"
          data-test="get-from"
          @click="pick(s)"
        >
          <i v-if="!off(s)" class="bi bi-download me-1" /><ProviderName :id="s.provider" /><span
            v-if="count(s)"
            class="text-secondary"
          >
            · {{ count(s) }}</span
          >
          <span v-if="why(s)" class="why text-secondary text-wrap text-break" :title="why(s)">{{
            why(s)
          }}</span>
        </button>
        <button
          v-if="other"
          type="button"
          class="opens dropdown-item border rounded small"
          :disabled="disabled || busy"
          data-test="get-from-other"
          @click="emit('other')"
        >
          <i class="bi bi-search me-1" />{{ t('volumes.from.another') }}
        </button>
      </div>
      <div v-if="checking" class="dropdown-header">{{ t('volumes.from.checking') }}</div>
    </DropMenu>
  </div>
</template>

<style scoped>
:deep(.get-from-menu) {
  width: 22rem;
  max-width: calc(100vw - 1rem);
}
/* a site's error can be long: all of it in the tooltip */
.why {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
}
</style>

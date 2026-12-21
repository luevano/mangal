<script setup lang="ts">
import { computed, ref, useSlots } from 'vue'
import { useI18n } from 'vue-i18n'
import MenuHead from '@/components/MenuHead.vue'
import { RouterLink } from 'vue-router'
import client, { ok } from '@/api/client'
import type { LibrarySource } from '@/api/schemas'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import TimeText from '@/components/TimeText.vue'
import WatchItem from '@/components/WatchItem.vue'
import RefreshDataButton from '@/components/RefreshDataButton.vue'
import { useAction } from '@/composables/useAction'
import { openLookedUp } from '@/composables/openLookedUp'
import { date } from '@/composables/format'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import { useWatches } from '@/stores/watches'

// a library manga's source, the same badge on every page: its provider's icon and name, ★
// for the current one (when there are several), yellow when the site lost it, dimmed with
// the reason when the provider is disabled or not installed. With manga (the library manga's
// id) it's the full menu: the id, open on the site (looked up when unknown), refresh, the
// provider page, watch; the slot adds to it; without either it's a plain badge
const props = defineProps<{
  source: LibrarySource
  star?: boolean
  manga?: number
  watch?: number
}>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const providers = useProviders()
const st = useStatus()
const watches = useWatches()
const action = useAction()
const slots = useSlots()
const off = computed(() => providers.offReason(props.source.provider))
const name = computed(() => providers.name(props.source.provider))
const cls = computed(
  () =>
    `badge ${props.source.gone ? 'text-bg-warning' : 'text-bg-secondary'} border-0${off.value ? ' opacity-50' : ''}`
)
const title = computed(() => {
  const s = props.source
  const parts = [
    t('library.source.title', { name: name.value, title: s.title ?? '', id: s.manga_id }),
    s.current ? t('library.source.title_current') : '',
    s.gone ? t('library.source.title_gone') : ''
  ]
  return parts.filter(Boolean).join(', ') + (off.value ? ` (${off.value})` : '')
})
// the watch on it: given, else from the watches list (the library list doesn't carry it)
const watchID = computed(
  () =>
    props.watch ??
    watches.list.find(
      (w) => w.provider === props.source.provider && w.manga_id === props.source.manga_id
    )?.id
)
function opened() {
  if (props.manga && props.watch === undefined && !watches.loaded) watches.load()
}
function changed() {
  if (props.watch === undefined) watches.load()
  emit('changed')
}

// its page: the url when known, else looked up (and kept); a gone one says so instead,
// refresh asks the site again (a stale or gone link)
const looking = ref(false)
async function openSource(refresh = false) {
  const s = props.source
  if (s.gone && !refresh) {
    useToasts().push(
      'warning',
      t('library.source.gone_toast', {
        title: s.title ?? '',
        name: name.value,
        date: date(s.gone)
      }),
      8000
    )
    return
  }
  looking.value = true
  const toast = useToasts().push('info', t('library.source.looking_up', { name: name.value }), 0)
  try {
    await action.run(() =>
      openLookedUp(async () => {
        const r = await ok(
          client.GET('/v1/library/mangas/{id}/source-url', {
            params: {
              path: { id: props.manga! },
              query: { provider: s.provider, manga_id: s.manga_id, refresh }
            }
          })
        )
        return r.url
      })
    )
  } finally {
    useToasts().dismiss(toast)
    looking.value = false
    emit('changed')
  }
}
// after a data refresh: the recorded link from the fresh answer (or it's gone)
async function relink() {
  await client.GET('/v1/library/mangas/{id}/source-url', {
    params: {
      path: { id: props.manga! },
      query: { provider: props.source.provider, manga_id: props.source.manga_id, refresh: true }
    }
  })
  emit('changed')
}
</script>

<template>
  <DropMenu
    v-if="manga || slots.default"
    :toggle-class="cls"
    :title="title"
    data-test="source"
    @opened="opened"
  >
    <template #toggle>
      <SiteIcon :provider="source.provider" /> {{ name
      }}<small v-if="off" class="fst-italic fw-normal ms-1">{{ off }}</small
      ><i v-if="star" class="bi bi-star-fill" :title="t('library.source.current')" />
    </template>
    <template v-if="manga">
      <MenuHead
        :label="t('library.source.id', { provider: name })"
        :value="source.manga_id"
        :copy-label="t('library.source.copy_id')"
        ><i18n-t
          v-if="source.moved"
          keypath="library.source.moved"
          tag="span"
          scope="global"
          class="ms-1"
          ><template #when><TimeText :at="source.moved" /></template></i18n-t
      ></MenuHead>
      <div v-if="off" class="dropdown-item-text small text-secondary">
        {{ t('library.source.off', { name, reason: off }) }}
      </div>
      <i18n-t
        v-if="source.gone"
        keypath="library.source.gone"
        tag="div"
        scope="global"
        class="dropdown-item-text small text-warning"
        ><template #name>{{ name }}</template
        ><template #when><TimeText :at="source.gone" /></template
      ></i18n-t>
      <a
        v-if="source.url && !source.gone"
        class="dropdown-item"
        :href="source.url"
        target="_blank"
        rel="noopener noreferrer"
        data-test="source-url"
        ><i class="bi bi-box-arrow-up-right me-2" />{{ t('library.source.open_on', { name }) }}</a
      >
      <button
        v-else-if="!source.gone && !off"
        class="dropdown-item"
        :disabled="looking"
        data-test="source-lookup"
        @click="openSource()"
      >
        <i class="bi bi-box-arrow-up-right me-2" />{{ t('library.source.open_on', { name }) }}
      </button>
      <button
        v-if="
          (source.url || source.gone) &&
          !off &&
          st.allows('GET /v1/library/mangas/{id}/source-url') &&
          !st.allows('POST /v1/providers/{provider}/manga/refresh')
        "
        class="dropdown-item"
        :disabled="looking"
        :title="t('library.source.refresh_link_title', { name })"
        data-test="source-refresh"
        @click="openSource(true)"
      >
        <i class="bi bi-arrow-repeat me-2" />{{ t('library.source.refresh_link') }}
      </button>
      <template v-if="!off">
        <RefreshDataButton
          :provider="source.provider"
          :manga-id="source.manga_id"
          item
          @refreshed="relink"
        />
        <RouterLink
          class="dropdown-item"
          :to="{
            name: 'provider-manga',
            params: { provider: source.provider, manga: source.manga_id }
          }"
          :title="t('library.source.provider_page_title', { name })"
          data-test="provider-page"
          ><i class="bi bi-broadcast me-2" />{{ t('library.source.provider_page') }}</RouterLink
        >
        <WatchItem
          v-if="source.current || watchID"
          :provider="source.provider"
          :manga-id="source.manga_id"
          :watch="watchID"
          :title="source.title"
          @changed="changed"
        />
      </template>
    </template>
    <slot />
  </DropMenu>
  <span v-else :class="cls" :title="title" data-test="source">
    <SiteIcon :provider="source.provider" /> {{ name
    }}<small v-if="off" class="fst-italic fw-normal ms-1">{{ off }}</small
    ><i v-if="star" class="bi bi-star-fill" :title="t('library.source.current')" />
  </span>
</template>

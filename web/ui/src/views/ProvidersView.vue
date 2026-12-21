<script setup lang="ts">
import { stateClass } from '@/composables/jobKinds'
import { useI18n } from 'vue-i18n'
import { computed, nextTick, ref } from 'vue'
import { useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Provider, ProvidersUpdate } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import SearchBar from '@/components/SearchBar.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useProviders } from '@/stores/providers'
import { useSearchPicks } from '@/stores/searchPicks'
import { useConfirm } from '@/stores/confirm'

const { t } = useI18n()

crumbs(() => [{ title: t('providers.title') }])
const router = useRouter()
const action = useAction()
const st = useStatus()
const { data, loading, error, load } = useLoad(() => ok(client.GET('/v1/providers')))
const update = ref<ProvidersUpdate>()

function sites(p: Provider): string[] {
  return [p.website ?? '', ...(p.mirrors ?? [])].filter(Boolean)
}

// prefer sets the provider's preferred website (the TUI's mirrors screen)
function prefer(p: Provider, mirror: string) {
  action
    .run(
      () =>
        ok(
          client.PUT('/v1/providers/{provider}/mirror', {
            params: { path: { provider: p.id } },
            body: { mirror }
          })
        ),
      t('providers.prefers', { name: p.name, mirror })
    )
    .then(() => load())
}

function updateAll() {
  action
    .run(
      () => ok(client.POST('/v1/providers/update')),
      (u) => t('providers.updated', u.providers.filter((x) => x.status === 'updated').length)
    )
    .then((u) => {
      if (u) update.value = u
      load()
      useProviders().reload()
    })
}
// disabling (providers.disabled, admin): left out of everything until enabled again; the
// disabled ones are listed apart, folded, in the configured order
const canDisable = computed(() => st.allows('PUT /v1/providers/{provider}/disabled'))
const showDisabled = ref(false)
// a hidden provider (not offered anymore, MANGA-121) isn't listed, as in the providers store
const offered = computed(() => (data.value ?? []).filter((p) => !p.hidden))
const groups = computed(() => [
  { off: false, list: offered.value.filter((p) => !p.disabled) },
  { off: true, list: offered.value.filter((p) => p.disabled) }
])
async function setDisabled(p: Provider, disabled: boolean) {
  if (
    disabled &&
    !(await useConfirm().ask({
      title: t('providers.disable.title', { name: p.name }),
      body: t('providers.disable.body'),
      verb: t('plan.verb.disable'),
      danger: true
    }))
  )
    return
  const r = await action.run(
    () =>
      ok(
        client.PUT('/v1/providers/{provider}/disabled', {
          params: { path: { provider: p.id } },
          body: { disabled }
        })
      ).then(() => true),
    disabled
      ? t('providers.disabled_done', { name: p.name })
      : t('providers.enabled_done', { name: p.name })
  )
  if (!r) return
  load()
  useProviders().reload()
}

// the search asks the providers switched on here (the same picks as the search page's)
const searchKey = 'mangal.search.providers'
const picks = useSearchPicks()
const q = ref('')
const ids = () => offered.value.map((p) => p.id)
// one provider's search, from its card
const queries = ref<Record<string, string>>({})
// one provider's search at a time, under its row (its 🔍 opens it, focused)
const searchOpen = ref('')
function toggleSearch(id: string) {
  searchOpen.value = searchOpen.value === id ? '' : id
  if (searchOpen.value)
    void nextTick(() =>
      document.querySelector<HTMLInputElement>(`[data-test="search-${id}"] input`)?.focus()
    )
}
const about = (p: Provider) => (p.description ? `${p.id} · ${p.description}` : p.id)
</script>

<template>
  <SearchBar
    v-model="q"
    narrow
    :placeholder="t('providers.search_placeholder')"
    :picks="searchKey"
    @submit="(s) => router.push({ name: 'multi-search', query: { q: s } })"
  >
    <span class="me-auto" />
    <button
      v-if="st.allows('POST /v1/providers/update')"
      class="btn btn-sm btn-outline-primary"
      :disabled="action.busy.value"
      :title="t('providers.update_tip')"
      data-test="update-providers"
      @click="updateAll"
    >
      <span v-if="action.busy.value" class="spinner-border spinner-border-sm me-1" />{{
        t('providers.update')
      }}
    </button>
  </SearchBar>
  <div v-if="update" class="alert alert-light small py-2" data-test="update-result">
    <button
      type="button"
      class="btn-close float-end"
      :aria-label="t('common.close')"
      @click="update = undefined"
    />
    <div v-for="u in update.providers" :key="u.dir">
      <span class="fw-semibold">{{ u.dir }}</span
      >: {{ u.status }}<span v-if="u.error" class="text-danger"> ({{ u.error }})</span>
    </div>
    <div v-for="pr in update.problems ?? []" :key="pr" class="text-warning">{{ pr }}</div>
  </div>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.length"
    :empty-text="t('providers.none')"
  />
  <template v-for="g in groups" :key="String(g.off)">
    <button
      v-if="g.off && g.list.length"
      type="button"
      class="btn btn-link text-reset text-decoration-none fw-semibold px-0 mt-4 mb-2"
      :aria-expanded="showDisabled"
      data-test="disabled-toggle"
      @click="showDisabled = !showDisabled"
    >
      <i class="bi small me-1" :class="showDisabled ? 'bi-chevron-down' : 'bi-chevron-right'" />{{
        t('providers.disabled_group')
      }}
      <span class="badge text-bg-secondary">{{ g.list.length }}</span>
    </button>
    <div
      v-if="!g.off || showDisabled"
      class="card provider-list mb-3"
      :data-test="g.off ? 'providers-off' : 'providers-on'"
    >
      <div
        v-for="p in g.list"
        :key="p.id"
        class="provider-row"
        :class="{ 'provider-dim': p.disabled || !picks.isOn(searchKey, p.id) }"
        data-test="provider"
      >
        <div class="provider-line">
          <span class="provider-name text-truncate" :title="`${p.name} ${p.version} · ${p.id}`"
            ><SiteIcon :provider="p.id" class="me-1" /><span class="fw-semibold">{{ p.name }}</span>
            <small class="text-secondary ms-1">{{ p.version }}</small></span
          >
          <span class="provider-about small text-secondary text-truncate" :title="about(p)">{{
            about(p)
          }}</span>
          <select
            v-if="p.mirrors?.length"
            class="form-select form-select-sm provider-mirror"
            :value="p.preferred"
            :title="t('providers.mirror_tip')"
            :aria-label="t('providers.site')"
            :disabled="!st.allows('PUT /v1/providers/{provider}/mirror')"
            :data-test="`mirror-${p.id}`"
            @change="prefer(p, ($event.target as HTMLSelectElement).value)"
          >
            <option v-for="site in sites(p)" :key="site" :value="site">
              {{ site === p.website ? t('providers.website', { site }) : site }}
            </option>
          </select>
          <template v-if="p.disabled">
            <span class="badge" :class="stateClass.disabled">{{ t('providers.disabled') }}</span>
            <button
              v-if="canDisable"
              type="button"
              class="btn btn-sm btn-outline-primary py-0"
              :disabled="action.busy.value"
              :data-test="`enable-${p.id}`"
              @click="setDisabled(p, false)"
            >
              <i class="bi bi-power me-1" />{{ t('providers.enable') }}
            </button>
          </template>
          <template v-else>
            <button
              type="button"
              class="btn btn-sm py-0"
              :class="searchOpen === p.id ? 'btn-secondary' : 'btn-outline-secondary'"
              :aria-expanded="searchOpen === p.id"
              :aria-label="t('providers.search_one', { name: p.name })"
              :title="t('providers.search_one', { name: p.name })"
              :data-test="`open-search-${p.id}`"
              @click="toggleSearch(p.id)"
            >
              <i class="bi bi-search" />
            </button>
            <div
              class="form-check form-switch mb-0 text-nowrap"
              :title="
                picks.isOn(searchKey, p.id)
                  ? t('providers.searched_tip')
                  : t('providers.left_out_tip')
              "
            >
              <input
                :id="`searched-${p.id}`"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :checked="picks.isOn(searchKey, p.id)"
                :data-test="`searched-${p.id}`"
                @change="picks.toggle(searchKey, p.id, ids())"
              />
              <label class="form-check-label small text-secondary" :for="`searched-${p.id}`">{{
                t('providers.in_multi_search')
              }}</label>
            </div>
            <button
              v-if="canDisable"
              type="button"
              class="btn btn-sm btn-link p-0 provider-power"
              :disabled="action.busy.value"
              :title="t('providers.disable.tip', { name: p.name })"
              :data-test="`disable-${p.id}`"
              @click="setDisabled(p, true)"
            >
              <i class="bi bi-power" />
            </button>
          </template>
        </div>
        <SearchBar
          v-if="!p.disabled && searchOpen === p.id"
          v-model="queries[p.id]"
          small
          class="mt-2"
          :placeholder="t('providers.search_one', { name: p.name })"
          :data-test="`search-${p.id}`"
          @submit="
            (s) => router.push({ name: 'search', params: { provider: p.id }, query: { q: s } })
          "
        />
      </div>
    </div>
  </template>
</template>

<style scoped>
/* a provider a line: name, what it is, its site, then its search, multi-search and power */
.provider-row {
  padding: 0.45rem 0.75rem;
  border-bottom: 1px solid var(--bs-border-color-translucent);
}
.provider-row:last-child {
  border-bottom: 0;
}
.provider-line {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  min-width: 0;
}
.provider-name {
  flex: 0 0 15rem;
  min-width: 0;
}
.provider-about {
  flex: 1 1 auto;
  min-width: 0;
}
.provider-mirror {
  width: auto;
  max-width: 14rem;
}
/* the switch-off button: grey (the provider is on), red only when it's about to be used */
.provider-power {
  color: var(--bs-secondary-color);
}
.provider-power:hover,
.provider-power:focus-visible {
  color: var(--bs-danger);
}
.provider-dim .provider-name,
.provider-dim .provider-about {
  opacity: 0.6;
}
@media (max-width: 767.98px) {
  .provider-line {
    flex-wrap: wrap;
  }
  .provider-name {
    flex: 1 1 0;
  }
  /* the switch's words go (its tooltip and the screen reader keep them): one line */
  .provider-line .form-check-label {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  .provider-about {
    order: 9;
    flex-basis: 100%;
  }
  .provider-mirror {
    order: 10;
    max-width: 100%;
  }
}
</style>

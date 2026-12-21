<script setup lang="ts">
import { stateClass } from '@/composables/jobKinds'
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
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
const groups = computed(() => [
  { off: false, list: (data.value ?? []).filter((p) => !p.disabled) },
  { off: true, list: (data.value ?? []).filter((p) => p.disabled) }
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
const ids = () => (data.value ?? []).map((p) => p.id)
// one provider's search, from its card
const queries = ref<Record<string, string>>({})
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
    <div v-if="!g.off || showDisabled" class="row g-2">
      <div v-for="p in g.list" :key="p.id" class="col-12 col-md-6 col-xl-4">
        <div
          class="card h-100"
          :class="{ 'opacity-75': p.disabled || !picks.isOn(searchKey, p.id) }"
          data-test="provider"
        >
          <div class="card-body">
            <div class="d-flex align-items-start gap-2">
              <h6 class="card-title mb-0 me-auto min-w-0 text-break">
                <SiteIcon :provider="p.id" class="me-1" />{{ p.name }}
                <small class="text-secondary">{{ p.version }}</small>
              </h6>
              <template v-if="p.disabled">
                <span class="badge" :class="stateClass.disabled">{{
                  t('providers.disabled')
                }}</span>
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
              <div
                v-else
                class="form-check form-switch form-check-reverse mb-0 text-nowrap"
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
                v-if="!p.disabled && canDisable"
                type="button"
                class="btn btn-sm btn-link text-danger p-0"
                :disabled="action.busy.value"
                :title="t('providers.disable.tip', { name: p.name })"
                :data-test="`disable-${p.id}`"
                @click="setDisabled(p, true)"
              >
                <i class="bi bi-power" />
              </button>
            </div>
            <div class="small text-secondary mb-2">
              {{ p.id }}<span v-if="p.description"> · {{ p.description }}</span>
            </div>
            <div
              v-if="p.mirrors?.length"
              class="input-group input-group-sm mb-2"
              :title="t('providers.mirror_tip')"
            >
              <span class="input-group-text">{{ t('providers.site') }}</span>
              <select
                class="form-select"
                :value="p.preferred"
                :disabled="!st.allows('PUT /v1/providers/{provider}/mirror')"
                :data-test="`mirror-${p.id}`"
                @change="prefer(p, ($event.target as HTMLSelectElement).value)"
              >
                <option v-for="site in sites(p)" :key="site" :value="site">
                  {{ site === p.website ? t('providers.website', { site }) : site }}
                </option>
              </select>
            </div>
            <SearchBar
              v-if="!p.disabled"
              v-model="queries[p.id]"
              small
              :placeholder="t('providers.search_one', { name: p.name })"
              :data-test="`search-${p.id}`"
              @submit="
                (s) => router.push({ name: 'search', params: { provider: p.id }, query: { q: s } })
              "
            />
          </div>
        </div>
      </div>
    </div>
  </template>
</template>

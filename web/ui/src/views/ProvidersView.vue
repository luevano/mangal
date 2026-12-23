<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { stateClass } from '@/composables/jobKinds'
import { useI18n } from 'vue-i18n'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Provider, ProvidersUpdate } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import ProviderDisabled from '@/components/ProviderDisabled.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useAction } from '@/composables/useAction'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useProviders } from '@/stores/providers'
import { useConfirm } from '@/stores/confirm'

const { t } = useI18n()

const router = useRouter()
const route = useRoute()
// the search is in the address: back from a manga returns to its results. p: the one
// provider searched
const q = computed(() => String(route.query.q ?? ''))
const one = computed(() => (route.query.p ? String(route.query.p) : undefined))
crumbs(() =>
  q.value
    ? [
        { title: t('providers.title'), to: { name: 'providers' } },
        {
          title: one.value
            ? t('search.crumb_provider', {
                provider: useProviders().name(one.value),
                q: t('search.quoted', { q: q.value })
              })
            : t('search.quoted', { q: q.value })
        }
      ]
    : [{ title: t('providers.title') }]
)
function open(provider: string, manga: string) {
  router.push({ name: 'provider-manga', params: { provider, manga } })
}
const action = useAction()
const st = useStatus()
const providers = useProviders()
const loading = ref(true)
onMounted(async () => {
  await providers.load()
  loading.value = false
})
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
    .then(() => providers.reload())
}

function updateAll() {
  action
    .run(
      () => ok(client.POST('/v1/providers/update')),
      (u) => t('providers.updated', u.providers.filter((x) => x.status === 'updated').length)
    )
    .then((u) => {
      if (u) update.value = u
      providers.reload()
    })
}
// disabling (providers.disabled, admin): left out of everything until enabled again; the
// disabled ones are listed apart, folded, in the configured order
const canDisable = computed(() => st.allows('PUT /v1/providers/{provider}/disabled'))
const showDisabled = ref(false)
const off = computed(() => providers.list.filter((p) => p.disabled))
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
  providers.reload()
}

const about = (p: Provider) => (p.description ? `${p.id} · ${p.description}` : p.id)
</script>

<template>
  <MultiSearch
    page
    goes
    :query="q"
    :one="one"
    @search="(s, p) => router.replace({ query: { q: s, p } })"
    @pick="(p, m) => open(p, m.id)"
    @open="open"
  >
    <template #bar>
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
    </template>
    <template #between>
      <ProviderDisabled v-if="one && providers.isDisabled(one)" :provider="one" />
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
        :loading="loading"
        :empty="!loading && !providers.error && !providers.list.length"
        :empty-text="t('providers.none')"
      />
    </template>
    <template #about="{ provider: p }">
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
    </template>
    <template #tools="{ provider: p }">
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
  </MultiSearch>
  <template v-if="off.length">
    <button
      type="button"
      class="btn btn-link text-reset text-decoration-none fw-semibold px-0 mt-4 mb-2"
      :aria-expanded="showDisabled"
      data-test="disabled-toggle"
      @click="showDisabled = !showDisabled"
    >
      <i class="bi small me-1" :class="showDisabled ? 'bi-chevron-down' : 'bi-chevron-right'" />{{
        t('providers.disabled_group')
      }}
      <span class="badge text-bg-secondary">{{ off.length }}</span>
    </button>
    <UnfoldBox :open="showDisabled"
      ><div class="card provider-list mb-3" data-test="providers-off">
        <div v-for="p in off" :key="p.id" class="provider-row provider-dim" data-test="provider">
          <div class="provider-line">
            <span class="provider-name text-truncate" :title="`${p.name} ${p.version} · ${p.id}`"
              ><SiteIcon :provider="p.id" class="me-1" /><span class="fw-semibold">{{
                p.name
              }}</span>
              <small class="text-secondary ms-1">{{ p.version }}</small></span
            >
            <span class="provider-about small text-secondary text-truncate" :title="about(p)">{{
              about(p)
            }}</span>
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
          </div>
        </div>
      </div></UnfoldBox
    >
  </template>
</template>

<style scoped>
/* the switch-off button: grey (the provider is on), red only when it's about to be used */
.provider-power {
  color: var(--bs-secondary-color);
}
.provider-power:hover,
.provider-power:focus-visible {
  color: var(--bs-danger);
}
</style>

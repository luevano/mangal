import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import client, { ok } from '@/api/client'
import type { Provider } from '@/api/schemas'
import { t } from '@/i18n'

// the providers, loaded once for every page (names for ids, the pickers); reload after a
// change to them (enabling, updates). list leaves out the hidden ones (not offered for new
// use); get and name know them, for their records
export const useProviders = defineStore('providers', () => {
  const all = ref<Provider[]>([])
  const list = computed(() => all.value.filter((p) => !p.hidden))
  const error = ref('')
  let loading: Promise<void> | undefined

  function reload() {
    loading = ok(client.GET('/v1/providers'))
      .then((l) => {
        all.value = l
        error.value = ''
      })
      .catch((e: unknown) => {
        error.value = String(e)
        loading = undefined
      })
    return loading
  }
  const load = () => loading ?? reload()
  const get = (id: string) => all.value.find((p) => p.id === id)
  const name = (id: string) => get(id)?.name ?? id
  // a record's provider: installed (listed, disabled or not), disabled (providers.disabled)
  const isInstalled = (id: string) => !!get(id)
  const isDisabled = (id: string) => !!get(id)?.disabled
  // why a record's provider can't be used: 'disabled', 'not installed', or '' (unknown until loaded)
  const offReason = (id: string) =>
    !id || !all.value.length
      ? ''
      : !get(id)
        ? t('app.provider_off.not_installed')
        : get(id)!.disabled
          ? t('app.provider_off.disabled')
          : ''
  // the ones to offer for searching and browsing
  const enabled = computed(() => list.value.filter((p) => !p.disabled))

  load()
  return { list, enabled, error, load, reload, get, name, isInstalled, isDisabled, offReason }
})

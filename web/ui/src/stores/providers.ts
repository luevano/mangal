import { defineStore } from 'pinia'
import { ref } from 'vue'
import client, { ok } from '@/api/client'
import type { Provider } from '@/api/schemas'

// the providers, loaded once for every page (names for ids, the pickers); reload after a
// change to them (enabling, updates)
export const useProviders = defineStore('providers', () => {
  const list = ref<Provider[]>([])
  const error = ref('')
  let loading: Promise<void> | undefined

  function reload() {
    loading = ok(client.GET('/v1/providers'))
      .then((l) => {
        list.value = l
        error.value = ''
      })
      .catch((e: unknown) => {
        error.value = String(e)
        loading = undefined
      })
    return loading
  }
  const load = () => loading ?? reload()
  const get = (id: string) => list.value.find((p) => p.id === id)
  const name = (id: string) => get(id)?.name ?? id

  load()
  return { list, error, load, reload, get, name }
})

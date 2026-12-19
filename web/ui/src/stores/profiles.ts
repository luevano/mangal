import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import client, { ok } from '@/api/client'
import type { Processing, ProcessingProfile } from '@/api/schemas'

// a profile's new owner: a user, or global
export type ProfileOwner = { owner: string } | { global: true }

// the processing profiles the login may use (the global ones, their own; a manager's
// everyone's and those without an owner), shared by every picker and the profiles page;
// changed through here so all of them follow
export const useProfiles = defineStore('profiles', () => {
  const list = ref<ProcessingProfile[]>([])
  const loaded = ref(false)
  const error = ref('')
  let loading: Promise<void> | undefined

  function reload() {
    loading = ok(client.GET('/v1/library/processing/profiles'))
      .then((l) => {
        list.value = l
        loaded.value = true
        error.value = ''
      })
      .catch((e: unknown) => {
        error.value = String(e)
        loading = undefined
      })
    return loading
  }
  const load = () => loading ?? reload()
  const get = (id: number) => list.value.find((p) => p.id === id)
  const global = computed(() => list.value.filter((p) => p.global))
  const mine = computed(() => list.value.filter((p) => p.mine))
  // other users' and those without an owner (a manager's list)
  const others = computed(() => list.value.filter((p) => !p.global && !p.mine))

  async function add(
    name: string,
    processing: Processing,
    isGlobal = false
  ): Promise<ProcessingProfile> {
    const p = await ok(
      client.POST('/v1/library/processing/profiles', {
        body: { name, processing, ...(isGlobal ? { global: true } : {}) }
      })
    )
    await reload()
    return p
  }
  async function save(
    id: number,
    name: string,
    processing: Processing,
    owner?: ProfileOwner
  ): Promise<ProcessingProfile> {
    const p = await ok(
      client.PUT('/v1/library/processing/profiles/{id}', {
        params: { path: { id } },
        body: { name, processing, ...owner }
      })
    )
    await reload()
    return p
  }
  async function remove(id: number) {
    await ok(client.DELETE('/v1/library/processing/profiles/{id}', { params: { path: { id } } }))
    await reload()
  }
  return { list, loaded, global, mine, others, error, load, reload, get, add, save, remove }
})

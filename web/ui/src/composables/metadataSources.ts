import { ref } from 'vue'
import client, { ok } from '@/api/client'
import type { MetadataSource } from '@/api/schemas'

// the metadata sites the server searches (AniList, Kitsu, …), asked once
const list = ref<MetadataSource[]>([])
let asked: Promise<MetadataSource[]> | undefined

export function loadMetadataSources(): Promise<MetadataSource[]> {
  asked ??= ok(client.GET('/v1/metadata/sources')).then(
    (r) => (list.value = r),
    (e) => {
      asked = undefined
      throw e
    }
  )
  return asked
}

export function useMetadataSources() {
  loadMetadataSources().catch(() => {})
  return list
}

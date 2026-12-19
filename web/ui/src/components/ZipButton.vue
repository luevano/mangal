<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import client from '@/api/client'
import { ApiError, errorMessage } from '@/api/errors'
import { mangaZipURL } from '@/api/urls'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'

// every downloaded chapter of the library manga in one zip. The browser saves it as it
// streams (a fetch would hold it in memory), so a check first gets a refusal (429: a zip of
// theirs or the server's limit) as a toast instead of a failed download.
const props = defineProps<{ manga: number }>()
const { t } = useI18n()
const st = useStatus()
const toasts = useToasts()
const busy = ref(false)

// pause keeps the button off for a few seconds (the server's Retry-After on a refusal)
function pause(seconds: number) {
  busy.value = true
  setTimeout(() => (busy.value = false), Math.min(Math.max(seconds, 3), 30) * 1000)
}

async function download() {
  if (busy.value) return
  busy.value = true
  try {
    const { error, response } = await client.GET('/v1/library/mangas/{id}/zip', {
      params: { path: { id: props.manga }, query: { check: true } }
    })
    if (response.ok) {
      // download: a refusal after all (another zip started meanwhile) stays a failed
      // download, the page doesn't go to the error
      const a = document.createElement('a')
      a.href = mangaZipURL(props.manga)
      a.download = ''
      a.click()
      pause(5)
      return
    }
    const e = new ApiError(
      response.status,
      error as ConstructorParameters<typeof ApiError>[1],
      response.statusText
    )
    if (e.code === 'zip_busy_user') toasts.push('warning', t('library.zip.busy_user'))
    else if (e.code === 'zip_busy_server') toasts.push('warning', t('library.zip.busy_server'))
    else toasts.push('danger', errorMessage(e))
    pause(Number(response.headers.get('Retry-After')) || 5)
  } catch (e) {
    toasts.push('danger', errorMessage(e))
    pause(5)
  }
}
</script>

<template>
  <a
    v-if="st.allows('GET /v1/library/mangas/{id}/zip')"
    class="btn btn-sm btn-outline-secondary"
    :class="{ disabled: busy }"
    :aria-disabled="busy"
    :href="mangaZipURL(manga)"
    :title="t('library.zip.title')"
    data-test="zip"
    @click.prevent="download"
    ><i class="bi bi-file-earmark-zip" /> {{ t('library.zip.button') }}</a
  >
</template>

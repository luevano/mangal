<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import HelpText from '@/components/HelpText.vue'
import SettingLink from '@/components/SettingLink.vue'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'

// how many of a library manga's next chapters are downloaded while someone reads it: its own
// number, or the server's (download.ahead); saved as it's changed
const props = defineProps<{ manga: number }>()
const { t } = useI18n()
const st = useStatus()
const MAX = 50

const params = () => ({ params: { path: { id: props.manga } } })
const ahead = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/ahead', params())),
  [() => props.manga]
)
const own = ref(false)
const chapters = ref(1)
const error = ref('')
watch(
  () => ahead.data.value,
  (a) => {
    if (!a) return
    own.value = a.own !== undefined
    chapters.value = a.own ?? (a.default || 1)
  }
)

async function save() {
  error.value = ''
  try {
    ahead.data.value = await ok(
      client.PUT('/v1/library/mangas/{id}/ahead', {
        ...params(),
        body: own.value ? { chapters: Number(chapters.value) } : {}
      })
    )
  } catch (e) {
    error.value = errorMessage(e)
  }
}
</script>

<template>
  <div v-if="ahead.data.value" class="w-100" data-test="ahead">
    <div class="d-flex flex-wrap align-items-center gap-2">
      <select
        v-model="own"
        class="form-select form-select-sm w-auto"
        :aria-label="t('library.settings.ahead')"
        :disabled="!st.allows('PUT /v1/library/mangas/{id}/ahead')"
        data-test="ahead-own"
        @change="save"
      >
        <option :value="false">
          {{
            t('library.settings.ahead_default', {
              n: ahead.data.value.default || t('library.settings.ahead_none')
            })
          }}
        </option>
        <option :value="true">{{ t('library.settings.ahead_own') }}</option>
      </select>
      <template v-if="own">
        <input
          id="ahead-chapters"
          v-model="chapters"
          type="number"
          min="0"
          :max="MAX"
          class="form-control form-control-sm ahead-number"
          :disabled="!st.allows('PUT /v1/library/mangas/{id}/ahead')"
          data-test="ahead-chapters"
          @change="save"
        />
        <label for="ahead-chapters">{{ t('library.settings.ahead_chapters') }}</label>
      </template>
      <SettingLink setting="download.ahead">{{
        t('processing.dialog.server_default')
      }}</SettingLink>
    </div>
    <div v-if="error" class="text-danger mt-1">{{ error }}</div>
    <HelpText class="mb-0">{{ t('library.settings.ahead_help') }}</HelpText>
  </div>
  <div v-else-if="ahead.error.value" class="text-danger">{{ ahead.error.value }}</div>
</template>

<style scoped>
.ahead-number {
  width: 5rem;
}
</style>

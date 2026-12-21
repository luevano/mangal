<script setup lang="ts">
import TimeText from '@/components/TimeText.vue'
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import type { LogEntry } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useI18n } from 'vue-i18n'
import { useEvents } from '@/stores/events'

const { t } = useI18n()
crumbs(() => [{ title: t('logs.title') }])
const events = useEvents()
const since = ref('1h')
const level = ref('info')
const grep = ref('')
const file = ref('')
const follow = ref(false)
const box = ref<HTMLElement>()
const live = ref<LogEntry[]>([])

const query = computed(() => ({
  since: since.value || undefined,
  level: level.value || undefined,
  grep: grep.value || undefined,
  file: file.value || undefined,
  limit: 500
}))
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/logs', { params: { query: query.value } })),
  [query]
)
const files = useLoad(() => ok(client.GET('/v1/logs/files')))

watch(data, () => (live.value = []))

const levels = ['debug', 'info', 'warn', 'error']
function levelOK(l: string) {
  return levels.indexOf(l) >= levels.indexOf(level.value || 'debug')
}
function grepOK(m: string) {
  if (!grep.value) return true
  try {
    return new RegExp(grep.value, /[A-Z]/.test(grep.value) ? '' : 'i').test(m)
  } catch {
    return m.includes(grep.value)
  }
}

let off: (() => void) | undefined
watch(follow, (on) => {
  off?.()
  off = undefined
  if (on)
    off = events.on('log', (e) => {
      const entry = e.data as LogEntry
      if (!entry || !levelOK(entry.level) || !grepOK(entry.message)) return
      if (file.value && entry.file !== file.value) return
      live.value.push(entry)
      if (live.value.length > 2000) live.value.splice(0, live.value.length - 2000)
    })
})
onUnmounted(() => off?.())

const entries = computed(() => [...(data.value ?? []), ...live.value])
watch(
  () => entries.value.length,
  async () => {
    if (!follow.value) return
    await nextTick()
    if (box.value) box.value.scrollTop = box.value.scrollHeight
  }
)

const levelClass: Record<string, string> = {
  error: 'text-danger',
  warn: 'text-warning-emphasis',
  debug: 'text-secondary'
}
</script>

<template>
  <form class="row g-2 mb-2" @submit.prevent>
    <div class="col-6 col-md-2">
      <input
        v-model.lazy.trim="since"
        class="form-control form-control-sm"
        :placeholder="t('logs.since_placeholder')"
        :title="t('logs.since')"
      />
    </div>
    <div class="col-6 col-md-2">
      <select v-model="level" class="form-select form-select-sm">
        <option v-for="l in levels" :key="l" :value="l">
          {{ t('logs.level_up', { level: l }) }}
        </option>
      </select>
    </div>
    <div class="col-12 col-md">
      <input
        v-model.lazy.trim="grep"
        class="form-control form-control-sm"
        :placeholder="t('logs.grep')"
      />
    </div>
    <div class="col-8 col-md-3">
      <select v-model="file" class="form-select form-select-sm">
        <option value="">{{ t('logs.every_file') }}</option>
        <option v-for="f in files.data.value ?? []" :key="f.name" :value="f.name">
          {{ f.name }}
        </option>
      </select>
    </div>
    <div class="col-4 col-md-auto d-flex align-items-center">
      <div class="form-check form-switch mb-0">
        <input
          id="lf"
          v-model="follow"
          class="form-check-input"
          type="checkbox"
          data-test="logs-follow"
        />
        <label class="form-check-label small" for="lf">{{ t('logs.follow') }}</label>
      </div>
    </div>
  </form>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !entries.length"
    :empty-text="t('logs.none')"
  />
  <div
    v-if="entries.length"
    ref="box"
    class="font-monospace small border rounded p-2"
    style="height: 70vh; overflow: auto"
    data-test="logs"
  >
    <div v-for="(e, i) in entries" :key="i" class="log-line" :class="levelClass[e.level]">
      <TimeText class="text-secondary" :at="e.time" mode="date" />
      <span class="log-level" :class="`log-${e.level}`">{{ e.level.toUpperCase() }}</span>
      <span>{{ e.message }}</span>
    </div>
  </div>
</template>

<style scoped>
/* a line's time, level and message as columns: the level fixed-width, coloured by kind */
.log-line {
  display: flex;
  gap: 0.6rem;
}
.log-line > time {
  flex: 0 0 auto;
  white-space: nowrap;
}
.log-line > :last-child {
  min-width: 0;
  overflow-wrap: anywhere;
}
.log-level {
  flex: 0 0 5ch;
  font-weight: 600;
}
.log-error .log-level,
.log-level.log-error {
  color: var(--bs-danger);
}
.log-level.log-warn {
  color: var(--bs-warning-text-emphasis);
}
.log-level.log-info {
  color: var(--bs-secondary-color);
  font-weight: normal;
}
.log-level.log-debug {
  color: var(--bs-secondary-color);
}
</style>

<script setup lang="ts">
import { computed } from 'vue'
import { useStatus } from '@/stores/status'
import { useEvents } from '@/stores/events'
import ThemePicker from '@/components/ThemePicker.vue'
import { useI18n } from 'vue-i18n'

const st = useStatus()
const ev = useEvents()
const { t } = useI18n()

const label = computed(() => {
  if (st.error) return t('health.status_badge.offline')
  if (!st.status) return '…'
  if (st.status.checking) return t('health.status_badge.checking')
  return t('health.status_badge.online')
})
const cls = computed(() => {
  if (st.error) return 'text-bg-danger'
  if (st.status?.checking) return 'text-bg-info'
  return ev.state === 'open' ? 'text-bg-success' : 'text-bg-warning'
})
// the library's health in short, for everyone (the findings need manage)
const health = computed(() => {
  const h = st.status?.health
  if (!h) return ''
  if (!h.errors && !h.warnings) return t('health.status_badge.fine')
  return t('health.status_badge.findings', { errors: h.errors, warnings: h.warnings })
})

const name = computed(() =>
  st.me?.kind === 'none' ? t('health.status_badge.no_login') : (st.me?.name ?? '')
)
const title = computed(() => {
  const s = st.status
  const parts = [
    s?.version ? t('health.widget.version', { version: s.version }) : '',
    s?.auth ? t('health.status_badge.as', { auth: s.auth }) : '',
    t('health.status_badge.permissions', {
      scopes: st.scopes.join(', ') || t('health.widget.none')
    }),
    ev.error
      ? t('health.status_badge.events_error', { state: ev.state, error: ev.error })
      : t('health.status_badge.events', { state: ev.state }),
    health.value
  ]
  if (st.error) parts.unshift(st.error)
  return parts.filter(Boolean).join(' · ')
})
</script>

<template>
  <span class="d-inline-flex align-items-center gap-2">
    <span class="badge" :class="cls" :title="title" data-test="status-badge">{{ label }}</span>
    <i
      v-if="st.status?.health?.errors"
      class="bi bi-exclamation-triangle text-danger"
      :title="health"
      data-test="health-errors"
    />
    <!-- the name hides on mid-size windows (the tabs need the room): it's in the tooltip -->
    <span
      v-if="st.me"
      class="small text-secondary text-nowrap d-inline-flex align-items-center"
      :title="`${name} · ${t('health.status_badge.permissions', { scopes: st.scopes.join(', ') })}`"
    >
      <i class="bi bi-person" /><span class="me-name ms-1" data-test="me">{{ name }}</span>
    </span>
    <ThemePicker />
    <button
      v-if="st.me?.kind === 'user'"
      class="btn btn-sm btn-outline-secondary py-0"
      :title="t('plan.verb.log_out')"
      data-test="logout"
      @click="st.logout()"
    >
      <i class="bi bi-box-arrow-right" />
    </button>
  </span>
</template>

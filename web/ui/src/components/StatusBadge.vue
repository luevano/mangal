<script setup lang="ts">
import { computed } from 'vue'
import { useStatus } from '@/stores/status'
import { useEvents } from '@/stores/events'

const st = useStatus()
const ev = useEvents()

const label = computed(() => {
  if (st.error) return 'offline'
  if (!st.status) return '…'
  if (st.status.checking) return 'checking'
  return 'online'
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
  if (!h.errors && !h.warnings) return 'library health: fine'
  return `library health: ${h.errors} errors, ${h.warnings} warnings`
})

const title = computed(() => {
  const s = st.status
  const parts = [s?.version ? `mangal ${s.version}` : '', s?.auth ? `as ${s.auth}` : '', `permissions: ${st.scopes.join(', ') || 'none'}`, `events: ${ev.state}${ev.error ? ` (${ev.error})` : ''}`, health.value]
  if (st.error) parts.unshift(st.error)
  return parts.filter(Boolean).join(' · ')
})
</script>

<template>
  <span class="d-inline-flex align-items-center gap-2">
    <span class="badge" :class="cls" :title="title" data-test="status-badge">{{ label }}</span>
    <i v-if="st.status?.health?.errors" class="bi bi-exclamation-triangle text-danger" :title="health" data-test="health-errors" />
    <!-- the name hides on mid-size windows (the tabs need the room): it's in the tooltip -->
    <span v-if="st.me" class="small text-secondary text-nowrap d-inline-flex align-items-center" :title="`${st.me.kind === 'none' ? 'no login' : st.me.name} · permissions: ${st.scopes.join(', ')}`">
      <i class="bi bi-person" /><span class="me-name ms-1" data-test="me">{{ st.me.kind === 'none' ? 'no login' : st.me.name }}</span>
    </span>
    <button v-if="st.me?.kind === 'user'" class="btn btn-sm btn-outline-secondary py-0" title="Log out" data-test="logout" @click="st.logout()">
      <i class="bi bi-box-arrow-right" />
    </button>
  </span>
</template>

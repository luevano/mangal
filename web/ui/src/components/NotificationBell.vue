<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import type { Notification } from '@/api/schemas'
import { useNotifications } from '@/stores/notifications'

const n = useNotifications()
const open = ref(false)

function toggle() {
  open.value = !open.value
  if (open.value) n.load()
}
function read(x: Notification) {
  if (!x.read) n.mark({ ids: [x.id] }, true)
}
// the menu closes when the focus leaves it (a click elsewhere, tab out)
function blur(e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) open.value = false
}
const badge = (level: Notification['level']) => (level === 'error' ? 'danger' : level)
</script>

<template>
  <div class="dropdown me-2" @focusout="blur" @keydown.esc="open = false">
    <button
      type="button"
      class="btn btn-sm btn-outline-secondary py-0"
      title="Notifications"
      :aria-label="n.unread ? `Notifications, ${n.unread} unread` : 'Notifications'"
      :aria-expanded="open"
      data-test="bell"
      @click="toggle"
    >
      <i class="bi bi-bell" />
      <span v-if="n.unread" class="badge rounded-pill text-bg-danger ms-1" data-test="unread">{{ n.unread }}</span>
    </button>
    <div v-if="open" class="dropdown-menu dropdown-menu-end show p-0 overflow-auto" style="width: min(32rem, 90vw); max-height: 70vh; right: 0; left: auto" data-test="bell-menu">
      <div class="d-flex align-items-center gap-2 px-3 py-2 border-bottom">
        <span class="fw-semibold me-auto">Notifications</span>
        <button type="button" class="btn btn-sm btn-link p-0" data-test="bell-mark-all" @click="n.mark({ all: true }, true)">Mark all read</button>
      </div>
      <div v-if="!n.latest.length" class="p-3 text-secondary small">No notifications.</div>
      <ul v-else class="list-group list-group-flush small">
        <li v-for="x in n.latest" :key="x.id" class="list-group-item list-group-item-action d-flex gap-2" :class="{ 'fw-semibold': !x.read }" role="button" data-test="bell-item" @click="read(x)">
          <span class="text-primary" :class="{ invisible: x.read }" title="unread">●</span>
          <span class="text-secondary text-nowrap">{{ new Date(x.at).toLocaleString() }}</span>
          <span class="badge align-self-start" :class="`text-bg-${badge(x.level)}`">{{ x.level }}</span>
          <span v-if="x.audience !== 'yours'" class="badge align-self-start text-bg-secondary" :title="`the server's, for ${x.audience}`">server</span>
          <span class="text-break">{{ x.text }}</span>
        </li>
      </ul>
      <div class="d-flex px-3 py-2 border-top small">
        <span v-if="n.total > n.latest.length" class="text-secondary me-auto" data-test="bell-more">+ {{ n.total - n.latest.length }} more</span>
        <span v-else class="me-auto" />
        <RouterLink :to="{ name: 'notifications' }" data-test="bell-all" @click="open = false">View all</RouterLink>
      </div>
    </div>
  </div>
</template>

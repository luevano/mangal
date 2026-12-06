<script setup lang="ts">
import TimeText from '@/components/TimeText.vue'
import LevelBadge from '@/components/LevelBadge.vue'
import DropMenu from '@/components/DropMenu.vue'
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import type { Notification } from '@/api/schemas'
import { useNotifications } from '@/stores/notifications'

const n = useNotifications()
const menu = ref<InstanceType<typeof DropMenu>>()
function read(x: Notification) {
  if (!x.read) n.mark({ ids: [x.id] }, true)
}
</script>

<template>
  <DropMenu
    ref="menu"
    class="me-2"
    toggle-class="btn btn-sm btn-outline-secondary py-0"
    :caret="false"
    align="end"
    menu-class="p-0 overflow-auto bell-menu"
    title="Notifications"
    :toggle-label="n.unread ? `Notifications, ${n.unread} unread` : 'Notifications'"
    toggle-test="bell"
    @opened="n.load()"
  >
    <template #toggle>
      <i class="bi bi-bell" />
      <span v-if="n.unread" class="badge rounded-pill text-bg-danger ms-1" data-test="unread">{{ n.unread }}</span>
    </template>
      <div class="d-flex align-items-center gap-2 px-3 py-2 border-bottom">
        <span class="fw-semibold me-auto">Notifications</span>
        <button type="button" class="btn btn-sm btn-link p-0" data-test="bell-mark-all" @click="n.mark({ all: true }, true)">Mark all read</button>
      </div>
      <div v-if="!n.latest.length" class="p-3 text-secondary small">No notifications.</div>
      <ul v-else class="list-group list-group-flush small">
        <li v-for="x in n.latest" :key="x.id" class="list-group-item list-group-item-action d-flex gap-2" :class="{ 'fw-semibold': !x.read }" role="button" data-test="bell-item" @click="read(x)">
          <span class="text-primary" :class="{ invisible: x.read }" title="unread">●</span>
          <TimeText class="text-secondary text-nowrap" :at="x.at" />
          <LevelBadge class="align-self-start" :level="x.level" />
          <span v-if="x.audience !== 'yours'" class="badge align-self-start text-bg-secondary" :title="`the server's, for ${x.audience}`">server</span>
          <span class="text-break">{{ x.text }}</span>
        </li>
      </ul>
      <div class="d-flex px-3 py-2 border-top small">
        <span v-if="n.total > n.latest.length" class="text-secondary me-auto" data-test="bell-more">+ {{ n.total - n.latest.length }} more</span>
        <span v-else class="me-auto" />
        <RouterLink :to="{ name: 'notifications' }" data-test="bell-all" @click="menu?.close()">View all</RouterLink>
      </div>
  </DropMenu>
</template>

<style scoped>
:deep(.bell-menu) {
  width: min(32rem, 90vw);
  max-height: 70vh;
}
</style>

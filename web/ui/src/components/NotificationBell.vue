<script setup lang="ts">
import TimeText from '@/components/TimeText.vue'
import LevelBadge from '@/components/LevelBadge.vue'
import DropMenu from '@/components/DropMenu.vue'
import { ref } from 'vue'
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import type { Notification } from '@/api/schemas'
import { useNotifications } from '@/stores/notifications'

// the bell by the status: it opens the latest; on the notifications page it widens (to the left)
// into that page's open tab, its name growing in
const n = useNotifications()
const route = useRoute()
const here = computed(() => route.name === 'notifications')
const menu = ref<InstanceType<typeof DropMenu>>()
function read(x: Notification) {
  if (!x.read) n.mark({ ids: [x.id] }, true)
}
</script>

<template>
  <DropMenu
    ref="menu"
    class="bell-slot me-2"
    :toggle-class="here ? 'btn btn-sm bell-tab here' : 'btn btn-sm btn-outline-secondary py-0 bell-tab'"
    :inert="here"
    :caret="false"
    align="end"
    menu-class="p-0 overflow-auto bell-menu"
    title="Notifications"
    :toggle-label="n.unread ? `Notifications, ${n.unread} unread` : 'Notifications'"
    toggle-test="bell"
    @opened="n.load()"
  >
    <template #toggle>
      <i class="bi bi-bell" /><span class="bell-label" :class="{ shown: here }">Notifications</span>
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
/* the name grows in when its page opens: width and fade, nothing else */
.bell-label {
  display: inline-block;
  max-width: 0;
  opacity: 0;
  overflow: hidden;
  vertical-align: bottom;
  white-space: nowrap;
  transition: max-width 0.25s ease, opacity 0.25s ease, margin 0.25s ease;
}
.bell-label.shown {
  max-width: 10rem;
  opacity: 1;
  margin-left: 0.25rem;
}
/* wide windows: sits on the tabs' line, so as the open tab it joins the page like the others */
@media (min-width: 992px) {
  .bell-slot {
    align-self: stretch;
    align-items: flex-end;
  }
  :deep(.bell-tab) {
    margin-bottom: 0.6rem;
    transition: all 0.25s ease;
  }
  :deep(.bell-tab.here) {
    margin-bottom: -1px;
    padding: 0.5rem 0.75rem;
    background: var(--bs-body-bg);
    border: 1px solid var(--bs-border-color);
    border-bottom: 0;
    border-radius: var(--bs-border-radius) var(--bs-border-radius) 0 0;
    color: var(--bs-emphasis-color);
  }
}
:deep(.bell-menu) {
  width: min(32rem, 90vw);
  max-height: 70vh;
}
</style>

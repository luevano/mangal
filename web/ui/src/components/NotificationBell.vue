<script setup lang="ts">
import TimeText from '@/components/TimeText.vue'
import LevelBadge from '@/components/LevelBadge.vue'
import DropMenu from '@/components/DropMenu.vue'
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { Notification } from '@/api/schemas'
import { vClickNotSelect } from '@/composables/clickNotSelect'
import { notificationTarget, notificationTo, useNotifications } from '@/stores/notifications'

// the bell by the status: it opens the latest; on the notifications page it widens (to the left)
// into that page's open tab, its name growing in
const n = useNotifications()
const route = useRoute()
const here = computed(() => route.name === 'notifications')
// open, a › says the bell again goes to the whole page
const router = useRouter()
const showing = ref(false)
function toggled(open: boolean) {
  if (!open) router.push({ name: 'notifications' })
}
const menu = ref<InstanceType<typeof DropMenu>>()
// a click reads it and, when it's about a page, goes there
function open(x: Notification) {
  if (!x.read) n.mark({ ids: [x.id] }, true)
  const to = notificationTo(x)
  if (!to) return
  menu.value?.close()
  void router.push(to)
}
</script>

<template>
  <DropMenu
    ref="menu"
    class="corner-slot"
    :toggle-class="here ? 'btn btn-sm corner-tab here' : 'btn btn-sm btn-outline-secondary py-0 corner-tab'"
    :inert="here"
    :caret="false"
    align="end"
    menu-class="p-0 overflow-auto bell-menu"
    title="Notifications"
    :toggle-label="n.unread ? `Notifications, ${n.unread} unread` : 'Notifications'"
    toggle-test="bell"
    @opened="(n.load(), (showing = true))"
    @closed="showing = false"
    @toggled="toggled"
  >
    <template #toggle>
      <i class="bi bi-bell" /><span class="corner-label" :class="{ shown: here }">Notifications</span><i class="bi bi-chevron-right corner-more" :class="{ shown: showing }" title="Again: all of them" />
      <span v-if="n.unread" class="badge rounded-pill text-bg-danger ms-1" data-test="unread">{{ n.unread }}</span>
    </template>
      <div class="d-flex align-items-center gap-2 px-3 py-2 border-bottom">
        <span class="fw-semibold me-auto">Notifications</span>
        <button type="button" class="btn btn-sm btn-outline-secondary py-0" data-test="bell-mark-all" @click="n.mark({ all: true }, true)">Mark all read</button>
        <button type="button" class="btn btn-sm btn-outline-secondary py-0" data-test="bell-all" @click="(menu?.close(), router.push({ name: 'notifications' }))">View all</button>
      </div>
      <div v-if="!n.latest.length" class="p-3 text-secondary small">No notifications.</div>
      <ul v-else class="list-group list-group-flush small">
        <li
          v-for="x in n.latest"
          v-click-not-select
          :key="x.id"
          class="list-group-item list-group-item-action d-flex gap-2 bell-item"
          :class="{ 'fw-semibold': !x.read, 'text-secondary': x.subject?.gone }"
          :role="notificationTo(x) ? 'link' : 'button'"
          tabindex="0"
          :aria-label="notificationTo(x) ? `${x.text}: go to ${notificationTarget(x)}` : undefined"
          data-test="bell-item"
          @click="open(x)"
          @keydown.enter="open(x)"
        >
          <span class="text-primary" :class="{ invisible: x.read }" title="unread">●</span>
          <TimeText class="text-secondary text-nowrap" :at="x.at" />
          <LevelBadge class="align-self-start" :level="x.level" />
          <span v-if="x.audience !== 'yours'" class="badge align-self-start text-bg-secondary" :title="`the server's, for ${x.audience}`">server</span>
          <span class="text-break me-auto">{{ x.text }}<span v-if="x.subject?.gone" data-test="gone"> (gone)</span></span>
          <i v-if="notificationTo(x)" class="bi bi-chevron-right goto-chevron align-self-center" aria-hidden="true" />
        </li>
      </ul>
      <div v-if="n.total > n.latest.length" class="px-3 py-2 border-top small text-secondary" data-test="bell-more">+ {{ n.total - n.latest.length }} more</div>
  </DropMenu>
</template>

<style scoped>
.goto-chevron {
  opacity: 0;
  color: var(--accent);
  transition: opacity 0.15s;
}
.bell-item:hover .goto-chevron,
.bell-item:focus-visible .goto-chevron {
  opacity: 1;
}
:deep(.bell-menu) {
  width: min(32rem, 90vw);
  max-height: 70vh;
}
</style>

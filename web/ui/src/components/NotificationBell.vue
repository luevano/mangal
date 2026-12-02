<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { useNotifications } from '@/stores/notifications'

const n = useNotifications()
</script>

<template>
  <RouterLink
    :to="{ name: 'notifications' }"
    class="btn btn-sm btn-outline-secondary py-0 me-2"
    title="Notifications"
    :aria-label="n.unread ? `Notifications, ${n.unread} unread` : 'Notifications'"
    data-test="bell"
  >
    <i class="bi bi-bell" />
    <span v-if="n.unread" class="badge rounded-pill text-bg-danger ms-1" data-test="unread">{{ n.unread }}</span>
  </RouterLink>
</template>

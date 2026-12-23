<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import StatusBadge from './StatusBadge.vue'
import NotificationBell from './NotificationBell.vue'
import GoToSearch from './GoToSearch.vue'
import CornerTab from './CornerTab.vue'
import { useStatus, type Operation } from '@/stores/status'
import { usePinned } from '@/composables/usePinned'
const { t } = useI18n()

const open = ref(false)
const nav = ref<HTMLElement>()
usePinned(nav, '--nav-h')
const st = useStatus()

// the TUI's windows, each with the operation it shows
const links: { name: string; title: string; icon: string; op?: Operation | Operation[] }[] = [
  { name: 'library', title: t('nav.library'), icon: 'bi-collection' },
  { name: 'providers', title: t('nav.providers'), icon: 'bi-search' },
  { name: 'watches', title: t('nav.watches'), icon: 'bi-eye' },
  { name: 'health', title: t('nav.health'), icon: 'bi-heart-pulse', op: 'GET /v1/health' },
  { name: 'downloads', title: t('nav.downloads'), icon: 'bi-download' },
  { name: 'jobs', title: t('nav.jobs'), icon: 'bi-list-task' },
  { name: 'history', title: t('nav.history'), icon: 'bi-clock-history' },
  // the bell, by the status: no tab of its own
  {
    name: 'notifications',
    title: t('nav.notifications'),
    icon: 'bi-bell',
    op: 'GET /v1/notifications'
  },
  { name: 'logs', title: t('nav.logs'), icon: 'bi-journal-text', op: 'GET /v1/logs' },
  {
    name: 'accounts',
    title: t('nav.accounts'),
    icon: 'bi-person-badge',
    // the trackers, or the users and tokens
    op: ['GET /v1/me/accounts', 'GET /v1/tokens']
  },
  // the bell's neighbour, by the status
  { name: 'config', title: t('nav.config'), icon: 'bi-gear' }
]
// a page under a tab (a manga in the library, the check runs) keeps that tab selected
const route = useRoute()
const inTab = (name: string) => route.path === `/${name}` || route.path.startsWith(`/${name}/`)
const allowed = computed(() =>
  links.filter((l) => !l.op || [l.op].flat().some((op) => st.allows(op)))
)
const shown = computed(() =>
  allowed.value.filter((l) => l.name !== 'notifications' && l.name !== 'config')
)
// the collapsed menu hides the tabs: the page's tab is named next to the brand
const here = computed(() => allowed.value.find((l) => inTab(l.name)))
</script>

<template>
  <nav ref="nav" class="navbar navbar-expand-lg bg-body-tertiary border-bottom app-tabs">
    <div class="container-fluid">
      <RouterLink class="navbar-brand" :to="{ name: 'library' }">mangal</RouterLink>
      <span v-if="here" class="navbar-text d-lg-none me-auto" data-test="nav-here"
        ><i class="bi me-1" :class="here.icon" />{{ here.title }}</span
      >
      <button
        class="navbar-toggler"
        type="button"
        :aria-label="t('nav.menu')"
        @click="open = !open"
      >
        <span class="navbar-toggler-icon" />
      </button>
      <div class="collapse navbar-collapse" :class="{ show: open }">
        <ul class="navbar-nav me-auto">
          <li v-for="l in shown" :key="l.name" class="nav-item">
            <!-- on mid-size windows the tabs are their icons (the name as tooltip), the current one named -->
            <RouterLink
              class="nav-link"
              :class="{ active: inTab(l.name) }"
              :to="{ name: l.name }"
              :title="l.title"
              :data-test="`nav-${l.name}`"
              @click="open = false"
            >
              <i class="bi" :class="l.icon" /><span class="tab-label ms-1">{{ l.title }}</span>
            </RouterLink>
          </li>
        </ul>
        <GoToSearch :pages="allowed" />
        <NotificationBell />
        <CornerTab name="config" :title="t('nav.config')" icon="bi-gear" />
        <StatusBadge />
      </div>
    </div>
  </nav>
</template>

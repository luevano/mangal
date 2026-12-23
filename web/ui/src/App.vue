<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { onMounted, onUnmounted, watch } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import AppNav from '@/components/AppNav.vue'
import AppCrumbs from '@/components/AppCrumbs.vue'
import JobBar from '@/components/JobBar.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import PlanDialog from '@/components/PlanDialog.vue'
import LoginDialog from '@/components/LoginDialog.vue'
import WatchDialog from '@/components/WatchDialog.vue'
import ToastHost from '@/components/ToastHost.vue'
import { loadShortcuts } from '@/composables/shortcuts'
import { useStatus } from '@/stores/status'
import { useEvents } from '@/stores/events'
import { useJobs } from '@/stores/jobs'
import { useWatches } from '@/stores/watches'
import { useChanges } from '@/stores/changes'
import { useNotifications } from '@/stores/notifications'
import { usePlan } from '@/stores/plan'

const route = useRoute()
const { t } = useI18n()
const router = useRouter()
const st = useStatus()
const events = useEvents()
const jobs = useJobs()
const watches = useWatches()
const notifications = useNotifications()
let timer: ReturnType<typeof setInterval> | undefined

// a finished plan dialog doesn't follow to another page (a manga's slug replaced isn't one)
const plan = usePlan()
watch(
  () => JSON.stringify([route.name, { ...route.params, slug: undefined }, route.query, route.hash]),
  () => {
    if (plan.step === 'done' || plan.step === 'error') plan.close()
  }
)

// the events and the jobs once logged in, again for another login
let started = false
async function startSession() {
  if (!st.me) return
  void loadShortcuts()
  if (!started) {
    const s = await st.refresh()
    events.start(s?.event_seq)
    started = true
  } else {
    await st.refresh()
    events.reconnect()
  }
  jobs.load()
  notifications.load()
}

// the login ended (logged out, a new password): back to the login page
watch(
  () => st.loggedIn,
  (logged) => {
    if (!logged && st.checked && !route.meta.public)
      router.push({ name: 'login', query: { next: route.fullPath } })
  }
)

onMounted(async () => {
  jobs.listen()
  watches.listen()
  useChanges().listen()
  st.listen()
  notifications.listen()
  st.onLoginChange(startSession)
  await router.isReady()
  await startSession()
  timer = setInterval(() => st.refresh(), 30000)
})

onUnmounted(() => clearInterval(timer))
</script>

<template>
  <template v-if="route.meta.bare">
    <RouterView />
  </template>
  <template v-else>
    <AppNav />
    <main class="container-fluid pt-2 pb-3">
      <div v-if="st.error" class="alert alert-danger py-2">
        {{ t('app.no_answer', { error: st.error }) }}
      </div>
      <div
        v-if="st.status?.restart_needed?.length"
        class="alert alert-warning py-2"
        data-test="restart-needed"
      >
        {{
          t(
            'app.restart_needed',
            { keys: st.status.restart_needed.join(', ') },
            st.status.restart_needed.length
          )
        }}
      </div>
      <AppCrumbs />
      <RouterView />
    </main>
    <JobBar />
  </template>
  <WatchDialog />
  <PlanDialog />
  <ConfirmDialog />
  <LoginDialog />
  <ToastHost />
</template>

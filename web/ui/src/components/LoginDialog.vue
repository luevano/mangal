<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import LoginForm from './LoginForm.vue'
import ModalShell from '@/components/ModalShell.vue'
import { useStatus } from '@/stores/status'

const route = useRoute()
const st = useStatus()
const reason = computed(() => {
  const who = st.me?.kind === 'user' ? ` You're logged in as ${st.me.name} (${st.scopes.join(', ')}).` : ''
  return `${st.loginReason || 'This needs a login.'}${who}`
})
</script>

<template>
  <ModalShell title="Log in" :open="st.loginAsked && !route.meta.public" data-test="login-dialog" @close="st.cancelLogin()">
    <LoginForm :reason="reason" />
  </ModalShell>
</template>

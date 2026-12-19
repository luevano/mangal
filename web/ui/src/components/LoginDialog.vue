<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import LoginForm from './LoginForm.vue'
import ModalShell from '@/components/ModalShell.vue'
import { useStatus } from '@/stores/status'
import { useI18n } from 'vue-i18n'

const route = useRoute()
const st = useStatus()
const { t } = useI18n()
const reason = computed(() => {
  const why = st.loginReason || t('login.dialog.needs')
  return st.me?.kind === 'user'
    ? t('login.dialog.as', { reason: why, name: st.me.name, scopes: st.scopes.join(', ') })
    : why
})
</script>

<template>
  <ModalShell
    :title="t('login.dialog.title')"
    :open="st.loginAsked && !route.meta.public"
    data-test="login-dialog"
    @close="st.cancelLogin()"
  >
    <LoginForm :reason="reason" />
  </ModalShell>
</template>

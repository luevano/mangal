<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ProcessingProfile } from '@/api/schemas'

// whose a processing profile is: global, nobody's (its user removed), another user's; the
// login's own shows nothing
defineProps<{ profile: ProcessingProfile }>()
const { t } = useI18n()
</script>

<template>
  <span v-if="profile.global" class="badge text-bg-info" data-test="profile-global">{{
    t('profiles.global')
  }}</span>
  <span
    v-else-if="profile.ownerless"
    class="badge text-bg-warning"
    :title="t('profiles.ownerless_tip')"
    data-test="profile-ownerless"
    >{{ t('profiles.ownerless') }}</span
  >
  <span v-else-if="!profile.mine" class="badge text-bg-light border" data-test="profile-owner">{{
    t('profiles.owner', { owner: profile.owner })
  }}</span>
</template>

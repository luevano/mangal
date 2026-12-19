<script setup lang="ts">
import type { ProcessingProfile } from '@/api/schemas'

// whose a processing profile is: global, nobody's (its user removed), another user's; the
// login's own shows nothing
defineProps<{ profile: ProcessingProfile }>()
</script>

<template>
  <span v-if="profile.global" class="badge text-bg-info" data-test="profile-global">global</span>
  <span
    v-else-if="profile.ownerless"
    class="badge text-bg-warning"
    title="Its user was removed: it keeps working, a manager gives it to someone"
    data-test="profile-ownerless"
    >no owner</span
  >
  <span v-else-if="!profile.mine" class="badge text-bg-light border" data-test="profile-owner"
    >{{ profile.owner }}'s</span
  >
</template>

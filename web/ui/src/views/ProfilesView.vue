<script setup lang="ts">
import client, { ok } from '@/api/client'
import HelpText from '@/components/HelpText.vue'
import ProfilesEditor from '@/components/ProfilesEditor.vue'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'

// the processing profiles, a page of their own under Config (ui-decisions.md "Processing
// profiles")
crumbs(() => [{ title: 'Config', to: { name: 'config' } }, { title: 'Processing profiles' }])
const info = useLoad(() => ok(client.GET('/v1/library/processing')))
</script>

<template>
  <HelpText class="mt-0 mb-3"
    >Named steps picked instead of setting each one: global ones are everyone's (an admin changes
    them), the others only yours. A manga using one gets its changes.</HelpText
  >
  <ProfilesEditor :info="info.data.value" />
</template>

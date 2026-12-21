<script setup lang="ts">
import client, { ok } from '@/api/client'
import HelpText from '@/components/HelpText.vue'
import ProfilesEditor from '@/components/ProfilesEditor.vue'
import { useLoad } from '@/composables/useLoad'
import { useI18n } from 'vue-i18n'

// the processing profiles and their editor: Config's Processing profiles pane, and the page
// /config/profiles (ui-decisions.md "Processing profiles")
const { t } = useI18n()
const info = useLoad(() => ok(client.GET('/v1/library/processing')))
</script>

<template>
  <HelpText class="mt-0 mb-3">{{ t('profiles.intro') }}</HelpText>
  <ProfilesEditor :info="info.data.value" />
</template>

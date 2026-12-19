<script setup lang="ts">
import client, { ok } from '@/api/client'
import HelpText from '@/components/HelpText.vue'
import ProfilesEditor from '@/components/ProfilesEditor.vue'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useI18n } from 'vue-i18n'

// the processing profiles, a page of their own under Config (ui-decisions.md "Processing
// profiles")
const { t } = useI18n()
crumbs(() => [{ title: t('config.title'), to: { name: 'config' } }, { title: t('profiles.title') }])
const info = useLoad(() => ok(client.GET('/v1/library/processing')))
</script>

<template>
  <HelpText class="mt-0 mb-3">{{ t('profiles.intro') }}</HelpText>
  <ProfilesEditor :info="info.data.value" />
</template>

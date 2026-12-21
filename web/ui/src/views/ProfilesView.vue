<script setup lang="ts">
import ProfilesPane from '@/components/ProfilesPane.vue'
import { crumbs } from '@/stores/crumbs'
import { useI18n } from 'vue-i18n'

// the processing profiles as a page of their own (Config shows them in its pane too)
const { t } = useI18n()
crumbs(() => [{ title: t('config.title'), to: { name: 'config' } }, { title: t('profiles.title') }])
</script>

<template>
  <ProfilesPane />
</template>

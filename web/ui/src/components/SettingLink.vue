<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a link to where a setting or a login is fixed: a small grey button with the icon (a gear by
// default) before the text. setting: Config filtered to that key, shown only to whoever may
// change it (to: anywhere else, the caller decides who sees it)
const props = withDefaults(
  defineProps<{ to?: RouteLocationRaw; setting?: string; icon?: string }>(),
  { to: undefined, setting: undefined, icon: 'bi-gear' }
)
const st = useStatus()
const target = computed(() => props.to ?? { name: 'config', query: { q: props.setting } })
const shown = computed(() => !props.setting || st.allows('PUT /v1/config/{key}'))
</script>

<template>
  <RouterLink
    v-if="shown"
    class="btn btn-setting"
    :to="target"
    :title="setting ? t('setting.config', { key: setting }) : undefined"
    ><i class="bi me-1" :class="icon" /><slot
  /></RouterLink>
</template>

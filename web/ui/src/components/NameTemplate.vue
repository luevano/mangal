<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import SettingLink from '@/components/SettingLink.vue'

const { t } = useI18n()

// the names a template gives, shown where they're used: an example (the server's), and the
// button to the setting
defineProps<{ setting: string; label: string; example?: string }>()
const emit = defineEmits<{ leave: [] }>()
</script>

<template>
  <div class="small d-flex flex-wrap align-items-center gap-1" data-test="name-template">
    <span>{{ label }}</span>
    <FileChip v-if="example" :path="example" />
    <SettingLink :setting="setting" @click="emit('leave')">{{ t('names.change') }}</SettingLink>
  </div>
</template>

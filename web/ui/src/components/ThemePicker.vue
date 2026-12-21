<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import DropMenu from '@/components/DropMenu.vue'
import { choice, loadUserTheme, setTheme, system, themes } from '@/composables/theme'

// the theme: System (the device's light or dark), or one of the themes; by the login's name
const { t } = useI18n()
const options = [{ id: system, label: 'theme.system', icon: 'bi-circle-half' }, ...themes]
const current = computed(() => options.find((o) => o.id === choice.value) ?? options[0]!)
onMounted(loadUserTheme)
</script>

<template>
  <DropMenu
    align="end"
    :caret="false"
    toggle-class="btn btn-sm btn-outline-secondary py-0"
    :title="`${t('theme.title')}: ${t(current.label)}`"
    :toggle-label="t('theme.title')"
    toggle-test="theme"
  >
    <template #toggle><i class="bi" :class="current.icon" /></template>
    <h6 class="dropdown-header">{{ t('theme.title') }}</h6>
    <button
      v-for="o in options"
      :key="o.id"
      class="dropdown-item"
      :class="{ active: o.id === choice }"
      role="menuitemradio"
      :aria-checked="o.id === choice"
      :data-test="`theme-${o.id}`"
      @click="setTheme(o.id)"
    >
      <i class="bi me-2" :class="o.icon" />{{ t(o.label) }}
    </button>
  </DropMenu>
</template>

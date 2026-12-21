<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import DropMenu from '@/components/DropMenu.vue'
import MenuHead from '@/components/MenuHead.vue'
import SizeWithVersions from '@/components/SizeWithVersions.vue'

// a library manga's folder as a badge (its size on it): the menu has the whole path to copy
// to: a link there instead (a provider manga's "in the library"), the slot its words
defineProps<{ path?: string; size?: number; all?: number; to?: RouteLocationRaw }>()
const { t } = useI18n()
</script>

<template>
  <RouterLink v-if="to" :to="to" class="badge text-bg-light border" data-test="folder-link"
    ><i class="bi bi-folder2" /><slot
  /></RouterLink>
  <DropMenu
    v-else-if="path"
    toggle-class="badge text-bg-light border"
    :title="path"
    toggle-test="folder-badge"
    data-test="folder"
  >
    <template #toggle
      ><i class="bi bi-folder2" /><template v-if="size">
        <SizeWithVersions :size="size" :all="all" /></template
    ></template>
    <MenuHead :value="path" :copy-label="t('library.folder.copy')" />
    <span v-if="size" class="dropdown-item-text" data-test="manga-size">
      {{ t('library.folder.size') }} <SizeWithVersions :size="size" :all="all" />
    </span>
  </DropMenu>
</template>

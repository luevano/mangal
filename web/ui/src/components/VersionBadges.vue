<script setup lang="ts">
import { computed } from 'vue'
import type { ChapterVersion } from '@/api/schemas'
import DropMenu from '@/components/DropMenu.vue'
import InfoTip from '@/components/InfoTip.vue'
import { badgeText, baseOf, comparable, pdfHelp, versionDiff, versionLabel } from '@/composables/versions'
import { useProviders } from '@/stores/providers'

// a chapter's other versions as badges (MANGA-102): hovering one says how it differs from
// the original, a click opens the same as a menu (with Compare for a repack)
const props = defineProps<{ versions: ChapterVersion[] }>()
const emit = defineEmits<{ compare: [v: ChapterVersion, base: ChapterVersion] }>()
const providerName = useProviders().name
const base = computed(() => baseOf(props.versions))
const others = computed(() => props.versions.filter((v) => !v.active))
const diff = (v: ChapterVersion) => versionDiff(v, base.value)
</script>

<template>
  <DropMenu
    v-for="v in others"
    :key="v.id"
    class="ms-1"
    :caret="false"
    toggle-class="badge rounded-pill text-bg-light border version-badge"
    :title="`${versionLabel(v, providerName)}\n${diff(v).join('\n')}`"
    toggle-test="version-badge"
    menu-class="small p-2"
  >
    <template #toggle>{{ badgeText(v, providerName) }}</template>
    <div class="fw-semibold">{{ versionLabel(v, providerName) }}</div>
    <div class="text-secondary">compared to the {{ base?.kind === 'original' ? 'original' : 'chapter' }}</div>
    <ul class="mb-0 ps-3" data-test="version-diff">
      <li v-for="d in diff(v)" :key="d">{{ d }}</li>
    </ul>
    <div v-if="v.kind === 'repack' && base && base.id !== v.id" class="mt-2">
      <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="!comparable(v, base)" data-test="compare-version" @click="emit('compare', v, base)">Compare side by side</button>
      <InfoTip v-if="!comparable(v, base)" :text="pdfHelp" data-test="compare-pdf" />
    </div>
  </DropMenu>
</template>

<style scoped>
:deep(.version-badge) {
  font-weight: normal;
  cursor: pointer;
}
</style>

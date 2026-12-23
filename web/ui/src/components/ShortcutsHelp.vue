<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import ModalShell from '@/components/ModalShell.vue'
import { keyCaps, setShortcuts, settings, shortcuts, useShortcuts } from '@/composables/shortcuts'

// the "?" of the menu: every shortcut there is right now (what's on the page brings its own),
// the menu's pages (g and their letter), and the switches
const props = defineProps<{ pages: { name: string; title: string; key: string }[] }>()
const { t } = useI18n()
const router = useRouter()
const open = ref(false)

useShortcuts(() => [
  { keys: '?', what: t('shortcuts.help'), group: 'anywhere', run: () => (open.value = true) },
  {
    keys: 'k',
    what: t('shortcuts.toggle'),
    group: 'anywhere',
    run: () => setShortcuts({ shown: !settings.value.shown })
  },
  ...props.pages.map((p) => ({
    keys: `g ${p.key}`,
    what: p.title,
    group: 'go' as const,
    run: () => void router.push({ name: p.name })
  }))
])
const groups = computed(() =>
  (['page', 'anywhere', 'go'] as const)
    .map((group) => {
      // one line per action, its other keys beside
      const rows = new Map<string, string[]>()
      for (const s of shortcuts.value)
        if (s.group === group) rows.set(s.what, [...(rows.get(s.what) ?? []), s.keys])
      // the page's come as its buttons do, in no order
      const list = [...rows]
      if (group === 'page') list.sort((a, b) => a[1][0]!.localeCompare(b[1][0]!))
      return { group, rows: list }
    })
    .filter((g) => g.rows.length)
)
</script>

<template>
  <span class="corner-slot d-inline-flex keyboard-only">
    <button
      type="button"
      class="btn btn-sm btn-outline-secondary py-0 corner-tab"
      :title="t('shortcuts.button')"
      :aria-label="t('shortcuts.button')"
      data-test="shortcuts-open"
      @click="open = true"
    >
      <i class="bi bi-question-lg" />
    </button>
    <ModalShell :title="t('shortcuts.title')" :open="open" dismissable @close="open = false">
      <div class="mb-3">
        <div v-for="k in ['on', 'shown'] as const" :key="k" class="form-check form-switch">
          <input
            :id="`shortcuts-${k}`"
            :checked="settings[k]"
            :disabled="k !== 'on' && !settings.on"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :data-test="`shortcuts-${k}`"
            @change="setShortcuts({ [k]: ($event.target as HTMLInputElement).checked })"
          />
          <label class="form-check-label" :for="`shortcuts-${k}`">{{ t(`shortcuts.${k}`) }}</label>
        </div>
      </div>
      <section
        v-for="g in groups"
        :key="g.group"
        class="mb-3"
        :class="{ 'opacity-50': !settings.on }"
        :data-test="`shortcuts-${g.group}`"
      >
        <div class="small text-secondary mb-1">{{ t(`shortcuts.group.${g.group}`) }}</div>
        <div class="shortcut-rows" :class="{ two: g.group === 'go' }">
          <div v-for="[what, all] in g.rows" :key="what" class="d-flex align-items-center gap-2">
            <span class="shortcut-keys">
              <template v-for="(keys, i) in all" :key="keys"
                ><span v-if="i" class="small text-secondary mx-1">{{ t('shortcuts.or') }}</span
                ><kbd v-for="k in keyCaps(keys)" :key="k" class="me-1">{{ k }}</kbd></template
              >
            </span>
            <span>{{ what }}</span>
          </div>
        </div>
      </section>
      <p class="small text-secondary mb-0">{{ t('shortcuts.others') }}</p>
    </ModalShell>
  </span>
</template>

<style scoped>
.shortcut-rows {
  display: grid;
  gap: 0.375rem 1rem;
}
.shortcut-rows.two {
  grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
}
.shortcut-keys {
  min-width: 4.25rem;
  white-space: nowrap;
}
</style>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
// FoldBar is a page's actions in a row, a group per kind (its colour: pages to look at, changes,
// admin changes); the ones that don't fit fold, from the end, into the Tools menu
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import DropMenu from '@/components/DropMenu.vue'
const { t } = useI18n()

export interface BarItem {
  key: string
  label: string
  kind: 'page' | 'change' | 'admin'
  to?: RouteLocationRaw
  run?: () => void
  // it opens a dialog (a plan, a form): "…" after its name
  opens?: boolean
  disabled?: boolean
}

const props = defineProps<{ items: BarItem[] }>()
const colour = { page: 'secondary', change: 'primary', admin: 'admin' } as const
// in the menu: grey text reads as disabled, pages are plain
const menuText = { page: '', change: 'text-primary', admin: 'text-admin' } as const
const gap = 8 // gap-2

const bar = ref<HTMLElement>()
const measure = ref<HTMLElement>()
const fit = ref(props.items.length)

// the groups of the shown items: neighbours of a kind
const groups = computed(() => {
  const out: BarItem[][] = []
  for (const it of props.items.slice(0, fit.value)) {
    const last = out[out.length - 1]
    if (last && last[0]!.kind === it.kind) last.push(it)
    else out.push([it])
  }
  return out
})
const folded = computed(() => props.items.slice(fit.value))

function layout() {
  if (!bar.value || !measure.value) return
  const widths = [...measure.value.children].map((e) => (e as HTMLElement).offsetWidth)
  const more = widths.pop()!
  const avail = bar.value.clientWidth
  // not laid out (hidden): all of them
  if (!avail) return void (fit.value = props.items.length)
  const upTo = (k: number) =>
    widths
      .slice(0, k)
      .reduce(
        (s, w, i) => s + w + (i > 0 && props.items[i]!.kind !== props.items[i - 1]!.kind ? gap : 0),
        0
      )
  let n = props.items.length
  if (upTo(n) > avail) while (n > 0 && upTo(n) + gap + more > avail) n--
  fit.value = n
}

const observer = new ResizeObserver(() => layout())
onMounted(() => {
  if (bar.value) observer.observe(bar.value)
  layout()
})
onBeforeUnmount(() => observer.disconnect())
watch(
  () => props.items.map((i) => i.key).join(),
  () => nextTick(layout)
)
</script>

<template>
  <div ref="bar" class="fold-bar d-flex gap-2 justify-content-end">
    <div
      v-for="g in groups"
      :key="g[0]!.key"
      class="btn-group btn-group-sm"
      :data-test="`bar-${g[0]!.kind}`"
    >
      <template v-for="it in g" :key="it.key">
        <RouterLink
          v-if="it.to"
          class="btn"
          :class="`btn-outline-${colour[it.kind]}`"
          :to="it.to"
          :data-test="it.key"
          >{{ it.label }}</RouterLink
        >
        <button
          v-else
          type="button"
          class="btn"
          :class="[`btn-outline-${colour[it.kind]}`, { opens: it.opens }]"
          :disabled="it.disabled"
          :data-test="it.key"
          @click="it.run?.()"
        >
          {{ it.label }}
        </button>
      </template>
    </div>
    <DropMenu
      v-if="folded.length"
      toggle-class="btn btn-sm btn-outline-accent"
      :label="t('app.tools')"
      align="end"
      toggle-test="bar-more"
    >
      <template v-for="(it, i) in folded" :key="it.key">
        <div v-if="i > 0 && folded[i - 1]!.kind !== it.kind" class="dropdown-divider" />
        <RouterLink
          v-if="it.to"
          class="dropdown-item"
          :class="menuText[it.kind]"
          :to="it.to"
          :data-test="it.key"
          >{{ it.label }}</RouterLink
        >
        <button
          v-else
          type="button"
          class="dropdown-item"
          :class="[menuText[it.kind], { opens: it.opens }]"
          :disabled="it.disabled"
          :data-test="it.key"
          @click="it.run?.()"
        >
          {{ it.label }}
        </button>
      </template>
    </DropMenu>
    <!-- every item and the menu, unseen: their widths -->
    <div ref="measure" class="fold-measure btn-group-sm" aria-hidden="true">
      <span
        v-for="it in items"
        :key="it.key"
        class="btn"
        :class="[`btn-outline-${colour[it.kind]}`, { opens: it.opens }]"
        >{{ it.label }}</span
      >
      <span class="btn btn-outline-accent dropdown-toggle">{{ t('app.tools') }}</span>
    </div>
  </div>
</template>

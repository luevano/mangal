<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { groupPieces, type Part, type Piece } from '@/composables/stacked'

// StackedBar is one whole split into its parts (ui-decisions.md "Storage bar"): a thin bar,
// each piece a categorical colour by its place in pieces (so a piece keeps its colour when
// others are hidden), pieces under `other` grouped into one striped Other (groupPieces), a
// legend under it (the end slot on its right). No tooltip: hovering or focusing a piece (or
// its legend entry) sets `active` to the keys it stands for, so the page highlights their
// rows, and pops the piece's name up above it; the page sets `active` from its rows the
// same way. The pieces grow in from nothing, and move when their sizes change. With a
// capacity (a disk) the bar is that whole: the pieces at their real width (a tiny one a
// hairline, still hoverable), then rest (the disk's other files, plain grey), then free
// track.
const props = withDefaults(
  defineProps<{
    pieces: Piece[]
    label: string
    format?: (n: number) => string
    // pieces under it form one Other when there are two of them at least
    other?: number
    // the bar's whole when it's more than the pieces (a disk's size), rest drawn after them
    capacity?: number
    rest?: Piece
  }>(),
  { format: (n: number) => String(n), other: 0 }
)
const active = defineModel<string[]>('active', { default: () => [] })
const { t } = useI18n()

const parts = computed(() => groupPieces(props.pieces, props.other))
const total = computed(() => parts.value.reduce((n, p) => n + p.value, 0))
const restValue = computed(() => Math.max(0, props.rest?.value ?? 0))
const scale = computed(() => Math.max(props.capacity ?? 0, total.value + restValue.value))
const free = computed(() => scale.value - total.value - restValue.value)
// drawn empty first, so the first sizes animate in too
const grown = ref(false)
onMounted(() => requestAnimationFrame(() => (grown.value = true)))

const share = (v: number) => {
  const pc = (v * 100) / total.value
  return pc > 0 && pc < 1 ? '<1%' : Math.round(pc) + '%'
}
// where its name pops up: centred over it, held in near the bar's ends
const align = computed(() => {
  let before = 0
  return parts.value.map((p) => {
    const mid = (before + p.value / 2) / scale.value
    before += p.value
    return mid < 0.15 ? 'start' : mid > 0.85 ? 'end' : 'mid'
  })
})

const isOn = (p: Part) => p.members.some((m) => active.value.includes(m.key))
const anyOn = computed(() => parts.value.some(isOn))
// over Other, the name of the one row hovered when it's a single one of its members
const pop = (p: Part) => {
  const on = p.members.filter((m) => active.value.includes(m.key))
  return p.slot === 0 && on.length === 1 ? on[0]!.label : p.label
}
const set = (p?: Part) => (active.value = p ? p.members.map((m) => m.key) : [])
const said = (p: Part) =>
  p.slot === 0
    ? t('common.stacked.other_piece', {
        names: p.members.map((m) => m.label).join(', '),
        value: props.format(p.value),
        share: share(p.value)
      })
    : t('common.stacked.piece', {
        name: p.label,
        value: props.format(p.value),
        share: share(p.value)
      })
</script>

<template>
  <div v-if="total > 0" class="stacked" :class="{ 'stacked-any': anyOn }" data-test="stacked-bar">
    <div class="stacked-bar" role="list" :aria-label="label">
      <div
        v-for="(p, i) in parts"
        :key="p.key"
        class="stacked-piece"
        :class="[p.slot ? `stacked-c${p.slot}` : 'stacked-other', { 'stacked-on': isOn(p) }]"
        :style="{ flexGrow: grown ? p.value / scale : 0 }"
        role="listitem"
        tabindex="0"
        :aria-label="said(p)"
        :data-test="`piece-${p.key}`"
        @mouseenter="set(p)"
        @mouseleave="set()"
        @focus="set(p)"
        @blur="set()"
      >
        <span class="stacked-pop" :class="`stacked-${align[i]}`" aria-hidden="true">{{
          pop(p)
        }}</span>
      </div>
      <div
        v-if="rest && restValue"
        class="stacked-piece stacked-rest"
        :class="{ 'stacked-on': active.includes(rest.key) }"
        :style="{ flexGrow: grown ? restValue / scale : 0 }"
        role="listitem"
        tabindex="0"
        :aria-label="t('common.stacked.piece_of', { name: rest.label, value: format(restValue) })"
        data-test="piece-rest"
        @mouseenter="active = [rest.key]"
        @mouseleave="set()"
        @focus="active = [rest.key]"
        @blur="set()"
      >
        <span
          class="stacked-pop"
          :class="(total + restValue / 2) / scale > 0.85 ? 'stacked-end' : 'stacked-mid'"
          aria-hidden="true"
          >{{ rest.label }}</span
        >
      </div>
      <div v-if="free > 0" class="stacked-free" :style="{ flexGrow: grown ? free / scale : 1 }" />
    </div>
    <div class="stacked-foot">
      <ul class="stacked-legend" aria-hidden="true">
        <li
          v-for="p in parts"
          :key="p.key"
          :class="{ 'stacked-on': isOn(p) }"
          :data-test="`legend-${p.key}`"
          @mouseenter="set(p)"
          @mouseleave="set()"
        >
          <span class="stacked-dot" :class="p.slot ? `stacked-c${p.slot}` : 'stacked-other'" />{{
            p.label
          }}
        </li>
        <li
          v-if="rest && restValue"
          :class="{ 'stacked-on': active.includes(rest.key) }"
          data-test="legend-rest"
          @mouseenter="active = [rest.key]"
          @mouseleave="set()"
        >
          <span class="stacked-dot stacked-rest" />{{ rest.label }}
        </li>
      </ul>
      <div v-if="$slots.end" class="stacked-end-slot"><slot name="end" /></div>
    </div>
  </div>
</template>

<style>
/* the pieces' colours (assets/theme: --mg-chart-*), global so a page can colour its rows
   with them too */
.stacked-c1 {
  background: var(--mg-chart-1);
}
.stacked-c2 {
  background: var(--mg-chart-2);
}
.stacked-c3 {
  background: var(--mg-chart-3);
}
.stacked-c4 {
  background: var(--mg-chart-4);
}
.stacked-c5 {
  background: var(--mg-chart-5);
}
.stacked-c6 {
  background: var(--mg-chart-6);
}
.stacked-c7 {
  background: var(--mg-chart-7);
}
.stacked-c8 {
  background: var(--mg-chart-8);
}
.stacked-other {
  background: var(--mg-chart-other);
}
.stacked-rest {
  background: color-mix(in srgb, var(--bs-secondary-color) 45%, transparent);
}
</style>

<style scoped>
/* room above the bar for the popped name, so nothing moves when it shows */
.stacked {
  padding-top: 1.2rem;
}
.stacked-bar {
  display: flex;
  gap: 2px;
  height: 8px;
  border-radius: 4px;
  background: var(--bs-tertiary-bg);
}
.stacked-free {
  flex-basis: 0;
  transition: flex-grow 0.5s ease-out;
}
.stacked-piece {
  position: relative;
  flex-basis: 0;
  /* a tiny piece still shows, as a hairline */
  min-width: 2px;
  border-radius: 2px;
  cursor: default;
  transition:
    flex-grow 0.5s ease-out,
    transform 0.15s,
    opacity 0.15s,
    filter 0.15s;
}
.stacked-piece:first-child {
  border-top-left-radius: 4px;
  border-bottom-left-radius: 4px;
}
.stacked-piece:last-child {
  border-top-right-radius: 4px;
  border-bottom-right-radius: 4px;
}
/* a bigger target than the 8px mark */
.stacked-piece::before {
  content: '';
  position: absolute;
  inset: -6px -3px;
}
.stacked-piece:focus-visible {
  outline: 2px solid var(--mg-focus);
  outline-offset: 2px;
}
.stacked-any .stacked-piece:not(.stacked-on) {
  opacity: 0.45;
}
.stacked-piece.stacked-on {
  transform: translateY(-2px);
  filter: brightness(1.15);
}
.stacked-pop {
  position: absolute;
  bottom: calc(100% + 3px);
  white-space: nowrap;
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1;
  color: var(--bs-body-color);
  opacity: 0;
  pointer-events: none;
  transition:
    opacity 0.15s,
    transform 0.15s;
}
.stacked-mid {
  left: 50%;
  transform: translate(-50%, 3px);
}
.stacked-start {
  left: 0;
  transform: translateY(3px);
}
.stacked-end {
  right: 0;
  transform: translateY(3px);
}
.stacked-on > .stacked-pop {
  opacity: 1;
}
.stacked-on > .stacked-mid {
  transform: translate(-50%, 0);
}
.stacked-on > .stacked-start,
.stacked-on > .stacked-end {
  transform: none;
}
.stacked-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0 0.75rem;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 0.75rem;
  color: var(--bs-secondary-color);
}
.stacked-legend li {
  display: flex;
  align-items: center;
  gap: 0.3rem;
  border-radius: 0.2rem;
  transition: color 0.15s;
}
.stacked-legend li.stacked-on {
  color: var(--bs-body-color);
}
.stacked-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 0.75rem;
  margin-top: 0.35rem;
}
.stacked-end-slot {
  margin-left: auto;
  font-size: 0.75rem;
}
.stacked-dot {
  width: 0.6rem;
  height: 0.6rem;
  border-radius: 50%;
  flex-shrink: 0;
}
@media (prefers-reduced-motion: reduce) {
  .stacked-piece,
  .stacked-pop,
  .stacked-legend li {
    transition: none;
  }
  .stacked-piece.stacked-on {
    transform: none;
  }
}
</style>

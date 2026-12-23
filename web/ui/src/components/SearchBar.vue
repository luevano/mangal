<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref, useId, useTemplateRef } from 'vue'
import { vShortcut } from '@/composables/shortcuts'
import FunnelMenu from '@/components/FunnelMenu.vue'
import ProviderFilter from '@/components/ProviderFilter.vue'
import { useRecentSearches, type SearchKind } from '@/stores/recentSearches'
import { useProviderPicks } from '@/stores/searchPicks'

const { t } = useI18n()

// the search box, one wherever a manga is searched (providers, the library, metadata sites),
// in FilterBox's look: the funnel with what it searches (picks: the providers asked, under
// that storage key, ids the ones to choose from), the text box, a red clear while there's
// text, then the Search button; after it what the page adds (the slot: by id, a page's
// buttons). history: the last searches of that kind under the box while it has the focus, the
// typed text narrowing them (↓ ↑ enter, or a click, searches one again; × forgets it). live: the results follow the text (v-model), no Search button. Not a form, so it
// can sit in a dialog's.
const q = defineModel<string>({ default: '' })
// small: a card's or a dialog's (small, no margin under it); narrow: room after it for more
const props = defineProps<{
  disabled?: boolean
  placeholder?: string
  small?: boolean
  narrow?: boolean
  live?: boolean
  picks?: string
  pickIds?: string[]
  // the picks are metadata sites
  pickSites?: boolean
  history?: SearchKind
}>()
const emit = defineEmits<{ submit: [q: string] }>()
const box = useTemplateRef<HTMLInputElement>('box')
// only a providers' search asks the providers store
const p = props.picks
  ? useProviderPicks(
      () => props.picks!,
      () => props.pickIds
    )
  : undefined
const recent = useRecentSearches()
const listID = useId()
const open = ref(false)
// typed since it opened: before, a filled-in title doesn't hide the others
const typed = ref(false)
const at = ref(-1)
const shown = computed(() => {
  if (!props.history || !open.value) return []
  const text = typed.value ? q.value.trim().toLowerCase() : ''
  return recent.lists[props.history].filter((s) => s.toLowerCase().includes(text)).slice(0, 8)
})
function show() {
  if (!props.history || open.value) return
  open.value = true
  typed.value = false
  at.value = -1
  void recent.load(props.history)
}
// text: the model follows a pick only on the next tick
function submit(text = q.value.trim()) {
  if (!text || props.live) return
  open.value = false
  if (props.disabled) return
  if (props.history) recent.add(props.history, text)
  emit('submit', text)
}
function pick(s: string) {
  q.value = s
  submit(s)
}
function key(e: KeyboardEvent) {
  if (e.key === 'Enter') {
    e.preventDefault()
    const s = shown.value[at.value]
    if (s) pick(s)
    else submit()
  } else if (e.key === 'Escape' && shown.value.length) {
    // the list only, not the dialog it's in
    e.preventDefault()
    open.value = false
  } else if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && props.history) {
    e.preventDefault()
    if (!open.value) return show()
    const n = shown.value.length + 1
    at.value = ((at.value + 1 + (e.key === 'ArrowDown' ? 1 : n - 1)) % n) - 1
  }
}
function typing() {
  if (!open.value) show()
  typed.value = true
  at.value = -1
}
function forget(s: string) {
  void recent.remove(props.history!, s)
  at.value = -1
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center" :class="{ 'mb-3': !small }">
    <div
      v-shortcut="
        !small && { keys: 'f', what: t('shortcuts.find'), run: () => (box?.focus(), box?.select()) }
      "
      class="search-box input-group position-relative"
      :class="{ 'input-group-sm': small, 'search-bar': narrow, 'flex-grow-1 w-auto': !narrow }"
      role="search"
      data-test="search-box"
      @focusout="
        (e) =>
          (e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null) ||
          (open = false)
      "
    >
      <FunnelMenu
        v-if="picks && p"
        :count="p.count.value"
        :on="!!p.count.value"
        :title="t(pickSites ? 'search.sites_searched' : 'search.providers_searched')"
        toggle-test="search-filters"
      >
        <ProviderFilter :storage-key="picks" :ids="pickIds" :sites="pickSites" />
      </FunnelMenu>
      <span v-else-if="live" class="input-group-text" :title="t('search.search')"
        ><i class="bi bi-search"
      /></span>
      <input
        v-model="q"
        ref="box"
        type="search"
        class="form-control"
        :placeholder="placeholder ?? t('search.placeholder')"
        :aria-label="placeholder ?? t('search.placeholder')"
        data-test="search-input"
        :role="history ? 'combobox' : undefined"
        :aria-expanded="history ? !!shown.length : undefined"
        :aria-controls="history ? listID : undefined"
        :aria-activedescendant="shown[at] ? `${listID}-${at}` : undefined"
        :autocomplete="history ? 'off' : undefined"
        @focus="show"
        @click="show"
        @input="typing"
        @keydown="key"
      />
      <button
        v-if="q"
        type="button"
        class="btn btn-outline-danger"
        :title="t('search.clear')"
        data-test="search-clear"
        @click="q = ''"
      >
        <i class="bi bi-x-lg" />
      </button>
      <button
        v-if="!live"
        class="btn btn-primary"
        type="button"
        :disabled="disabled || !q.trim()"
        data-test="search-submit"
        @click="submit()"
      >
        <i class="bi bi-search" /><span v-if="!small" class="ms-1">{{ t('search.search') }}</span>
      </button>
      <!-- the box keeps the focus while its list is used (mousedown) -->
      <Transition name="recent">
        <div
          v-if="shown.length"
          class="dropdown-menu show recent"
          data-test="recent-searches"
          @mousedown.prevent
        >
          <div class="d-flex align-items-center px-3 pb-1 small text-secondary">
            {{ t('search.recent') }}
            <button
              type="button"
              class="btn btn-sm btn-outline-secondary py-0 ms-auto"
              data-test="recent-clear"
              @click="recent.remove(history!)"
            >
              <i class="bi bi-trash me-1" />{{ t('search.recent_clear') }}
            </button>
          </div>
          <div :id="listID" role="listbox" :aria-label="t('search.recent')">
            <div
              v-for="(s, i) in shown"
              :id="`${listID}-${i}`"
              :key="s"
              class="dropdown-item d-flex align-items-center gap-2 pe-2"
              :class="{ 'recent-at': i === at }"
              role="option"
              :aria-selected="i === at"
              data-test="recent-search"
              @click="pick(s)"
            >
              <i class="bi bi-clock-history text-secondary" />
              <span class="text-truncate me-auto">{{ s }}</span>
              <button
                type="button"
                class="btn btn-sm py-0 px-1 text-secondary"
                tabindex="-1"
                :title="t('search.recent_remove')"
                data-test="recent-remove"
                @click.stop="forget(s)"
              >
                <i class="bi bi-x-lg" />
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.search-bar {
  max-width: 32rem;
}
.recent {
  top: 100%;
  left: 0;
  right: 0;
  margin-top: 0.125rem;
}
.recent .dropdown-item {
  cursor: pointer;
}
.recent-at {
  background: var(--bs-tertiary-bg);
}
.recent-enter-active,
.recent-leave-active {
  transition: opacity 0.15s ease;
}
.recent-enter-from,
.recent-leave-to {
  opacity: 0;
}
/* the browser's own clear: the red one is ours */
input[type='search']::-webkit-search-cancel-button {
  display: none;
}
</style>

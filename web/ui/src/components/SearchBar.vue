<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FunnelMenu from '@/components/FunnelMenu.vue'
import ProviderFilter from '@/components/ProviderFilter.vue'
import { useProviderPicks } from '@/stores/searchPicks'

const { t } = useI18n()

// the search box, one wherever a manga is searched (providers, the library, metadata sites),
// in FilterBox's look: the funnel with what it searches (picks: the providers asked, under
// that storage key, ids the ones to choose from), the text box, a red clear while there's
// text, then the Search button; after it what the page adds (the slot: by id, a page's
// buttons). live: the results follow the text (v-model), no Search button. Not a form, so it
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
}>()
const emit = defineEmits<{ submit: [q: string] }>()
// only a providers' search asks the providers store
const p = props.picks
  ? useProviderPicks(
      () => props.picks!,
      () => props.pickIds
    )
  : undefined
function submit() {
  if (q.value.trim() && !props.live) emit('submit', q.value.trim())
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center" :class="{ 'mb-3': !small }">
    <div
      class="search-box input-group"
      :class="{ 'input-group-sm': small, 'search-bar': narrow, 'flex-grow-1 w-auto': !narrow }"
      role="search"
      data-test="search-box"
    >
      <FunnelMenu
        v-if="picks && p"
        :count="p.count.value"
        :on="!!p.count.value"
        :title="t('search.providers_searched')"
        toggle-test="search-filters"
      >
        <ProviderFilter :storage-key="picks" :ids="pickIds" />
      </FunnelMenu>
      <span v-else-if="live" class="input-group-text" :title="t('search.search')"
        ><i class="bi bi-search"
      /></span>
      <input
        v-model="q"
        type="search"
        class="form-control"
        :placeholder="placeholder ?? t('search.placeholder')"
        :aria-label="placeholder ?? t('search.placeholder')"
        data-test="search-input"
        @keydown.enter.prevent="submit"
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
        @click="submit"
      >
        <i class="bi bi-search" /><span v-if="!small" class="ms-1">{{ t('search.search') }}</span>
      </button>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.search-bar {
  max-width: 32rem;
}
/* the browser's own clear: the red one is ours */
input[type='search']::-webkit-search-cancel-button {
  display: none;
}
</style>

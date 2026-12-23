<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { metadataIconURL, providerIconURL } from '@/api/urls'

// a provider's or metadata source's site icon (fetched by the server); without one, a
// metadata source's code (MU: its site refuses the icon at times), nothing for a provider
const props = defineProps<{ provider?: string; source?: string; title?: string }>()
const src = computed(() =>
  props.provider
    ? providerIconURL(props.provider)
    : props.source
      ? metadataIconURL(props.source)
      : ''
)
const failed = ref(false)
watch(src, () => (failed.value = false))
</script>

<template>
  <img
    v-if="src && !failed"
    :src="src"
    class="site-icon"
    alt=""
    :title="title"
    loading="lazy"
    @error="failed = true"
  />
  <span
    v-else-if="source && failed"
    class="site-icon site-letters"
    :title="title"
    aria-hidden="true"
    data-test="site-letters"
    >{{ source.slice(0, 2).toUpperCase() }}</span
  >
</template>

<style scoped>
.site-letters {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 0.15rem;
  background: var(--bs-tertiary-bg);
  color: var(--bs-body-color);
  font-size: 0.55rem;
  font-weight: 700;
  line-height: 1;
}
</style>

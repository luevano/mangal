<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

// why the provider can't give the chapter, by its title: red when nobody can read it there
// (retired, no pages), yellow when it's elsewhere or needs an account. An external one opens
// the site's page.
const props = defineProps<{ reason: string; url?: string }>()
const { t } = useI18n()
const dead = computed(() => props.reason === 'retired' || props.reason === '0 pages')
// from the provider's site: only a web page is a link
const link = computed(() => (/^https?:\/\//i.test(props.url ?? '') ? props.url : undefined))
</script>

<template>
  <component
    :is="link ? 'a' : 'span'"
    class="badge ms-1"
    :class="dead ? 'text-bg-danger' : 'text-bg-warning'"
    v-bind="link ? { href: link, target: '_blank', rel: 'noopener noreferrer' } : {}"
    :title="
      link
        ? t('library.chapters.open_external', { url: link })
        : t('library.chapters.unavailable_tip', { reason })
    "
    data-test="unavailable"
    ><i v-if="!link" class="bi" :class="dead ? 'bi-x-circle' : 'bi-lock'" />{{ reason
    }}<i v-if="link" class="bi bi-box-arrow-up-right"
  /></component>
</template>

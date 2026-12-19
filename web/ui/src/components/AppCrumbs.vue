<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import { backPath, useCrumbs } from '@/stores/crumbs'
const { t } = useI18n()
const c = useCrumbs()
const router = useRouter()
// the last crumb is the page itself: shown as where you are, when there's a trail to it
const parents = computed(() => c.list.slice(0, -1))
const current = computed(() => c.list[c.list.length - 1])
const href = (to: RouteLocationRaw) => router.resolve(to).href
// the crumb of the page you came from is the browser's back (it keeps that page as it was)
function go(e: MouseEvent, to: RouteLocationRaw) {
  if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return
  e.preventDefault()
  if (router.resolve(to).fullPath === backPath()) router.back()
  else router.push(to)
}
</script>

<template>
  <h1 v-if="c.list.length" class="visually-hidden">{{ c.list[c.list.length - 1]!.title }}</h1>
  <nav v-if="parents.length" :aria-label="t('app.breadcrumb')">
    <ol class="breadcrumb crumbs small mb-3" data-test="crumbs">
      <li v-for="(cr, i) in parents" :key="i" class="breadcrumb-item">
        <a v-if="cr.to" class="crumb" :href="href(cr.to)" @click="go($event, cr.to)">{{
          cr.title
        }}</a>
        <span v-else class="crumb">{{ cr.title }}</span>
      </li>
      <li class="breadcrumb-item active" aria-current="page">
        <span class="crumb crumb-current text-truncate">{{ current!.title }}</span>
      </li>
    </ol>
  </nav>
</template>

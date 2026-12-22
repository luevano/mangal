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
  <!-- the crumbs, and on their right a page's own buttons (a manga's: MangaHeader puts them
       in #crumb-actions) -->
  <div class="crumb-row">
    <!-- slides open when the page you are on gets them (a search), not on another page -->
    <Transition name="unfold" :css="c.inPage">
      <nav v-if="parents.length" class="unfold min-w-0" :aria-label="t('app.breadcrumb')">
        <div class="unfold-clip">
          <ol class="breadcrumb crumbs small" data-test="crumbs">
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
        </div>
      </nav>
    </Transition>
    <div id="crumb-actions" class="crumb-actions" />
  </div>
</template>

<style scoped>
.crumb-row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 0 0.5rem;
}
/* the space under the row, in what slides (with the clip's own) */
.crumbs {
  margin-bottom: 0.8rem;
}
.crumb-row:not(:has(nav)):has(> .crumb-actions:empty) {
  display: none;
}
/* the buttons keep to the right and one line: one unfolding (All read) grows to the left */
.crumb-actions {
  margin-left: auto;
  margin-bottom: 1rem;
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 0.5rem;
}
.crumb-actions:empty {
  display: none;
}
/* phones: the buttons on their own line under the crumbs, wrapping */
@media (max-width: 575.98px) {
  .crumb-actions {
    margin-left: 0;
    flex-wrap: wrap;
  }
  .crumb-row:has(> .crumb-actions:not(:empty)) .crumbs {
    margin-bottom: 0.3rem;
  }
}
</style>

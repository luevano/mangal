<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { ref, useSlots } from 'vue'
import { coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import MangaChip from '@/components/MangaChip.vue'
import { usePlan } from '@/stores/plan'

// a row of a plan or a result: the library manga's cover (or another image), its title and
// badges on the right; the default slot is its detail, under it (opened by a click when
// expandable, else always shown); with a slug, the library manga's reference among the badges
const props = defineProps<{
  manga?: number
  slug?: string
  cover?: string
  title?: string
  expandable?: boolean
  opened?: boolean
}>()
const slots = useSlots()
const open = ref(!!props.opened)
</script>

<template>
  <li class="list-group-item px-2 py-1" data-test="plan-row">
    <component
      :is="expandable ? 'button' : 'div'"
      :type="expandable ? 'button' : undefined"
      class="d-flex gap-2 align-items-center w-100 p-0 text-start"
      :class="{ 'btn btn-link btn-sm text-reset text-decoration-none': expandable }"
      :aria-expanded="expandable ? open : undefined"
      @click="expandable && (open = !open)"
    >
      <i
        v-if="expandable"
        class="bi small"
        :class="open ? 'bi-chevron-down' : 'bi-chevron-right'"
      />
      <CoverImg v-if="manga !== undefined || cover" size="thumb" :src="cover ?? coverURL(manga!)" />
      <span class="text-break"
        ><slot name="title">{{ title }}</slot></span
      >
      <span
        v-if="slots.badges || (manga !== undefined && slug !== undefined)"
        class="ms-auto d-flex flex-wrap gap-1 justify-content-end align-items-center"
        ><MangaChip
          v-if="manga !== undefined && slug !== undefined"
          :id="manga"
          :slug="slug"
          :title="title"
          @navigate="usePlan().close()" /><slot name="badges"
      /></span>
    </component>
    <UnfoldBox :open="!!(slots.default && (!expandable || open))"
      ><div
        class="plan-row-detail my-1"
        :class="{ 'ms-4': expandable }"
        data-test="plan-row-detail"
      >
        <slot /></div
    ></UnfoldBox>
  </li>
</template>

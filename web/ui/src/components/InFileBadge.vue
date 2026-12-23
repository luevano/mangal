<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'

// on a chapter that's in its volume's file, in the chapters' and the volumes' lists: a click
// shows the chapter in the other one (to; none: only a mark). packed: it has no file of its own
const props = defineProps<{ volume: number; packed?: boolean; to?: 'volumes' | 'chapters' }>()
const emit = defineEmits<{ show: [] }>()
const { t } = useI18n()
const title = computed(() =>
  [
    t(`volumes.in_file_tips.${props.packed ? 'packed' : 'kept'}`, { n: num(props.volume) }),
    ...(props.to ? [t(`volumes.show_in.${props.to}`)] : [])
  ].join(' ')
)
</script>

<template>
  <component
    :is="to ? 'button' : 'span'"
    :type="to ? 'button' : undefined"
    class="badge text-bg-light border ms-1 fw-normal"
    :title="title"
    :aria-label="title"
    data-test="in-file"
    @click="to && emit('show')"
    ><i class="bi" :class="packed ? 'bi-journal-bookmark-fill' : 'bi-journal-bookmark'"
  /></component>
</template>

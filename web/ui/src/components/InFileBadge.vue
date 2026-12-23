<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'

// how a chapter in a volume is on disk, in the chapters' and the volumes' lists: in the
// volume's file (its own kept, or packed: only there) or a file of its own. A click shows the
// chapter in the other list (to; none: only a mark)
const props = defineProps<{
  volume: number
  inFile?: boolean
  packed?: boolean
  to?: 'volumes' | 'chapters'
}>()
const emit = defineEmits<{ show: [] }>()
const { t } = useI18n()
const state = computed(() => (props.packed ? 'packed' : props.inFile ? 'kept' : 'own'))
const icons = {
  packed: 'bi-journal-bookmark-fill',
  kept: 'bi-journal-bookmark',
  own: 'bi-file-earmark'
}
const title = computed(() =>
  [
    t(`volumes.chapter_on_disk.${state.value}`, { n: num(props.volume) }),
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
    ><i class="bi" :class="[icons[state], { 'text-secondary': state === 'own' }]"
  /></component>
</template>

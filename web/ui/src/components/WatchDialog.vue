<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import FormModal from '@/components/FormModal.vue'
import WatchFields from '@/components/WatchFields.vue'
import { watchOptions } from '@/composables/watchOptions'
import { useWatching } from '@/stores/watching'

// how a manga is watched, before it is (useWatching)
const { t } = useI18n()
const w = useWatching()
const options = ref(watchOptions())
watch(
  () => w.asked,
  (m) => m && (options.value = watchOptions())
)
</script>

<template>
  <FormModal
    :title="t('watches.item.title', { title: w.asked?.title ?? w.asked?.mangaId ?? '' })"
    :open="!!w.asked"
    :submit-text="t('watches.item.watch')"
    data-test="watch-dialog"
    @close="w.asked = undefined"
    @submit="w.add(options)"
  >
    <WatchFields v-model="options" />
  </FormModal>
</template>

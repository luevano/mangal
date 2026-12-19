<script setup lang="ts">
import FormModal from '@/components/FormModal.vue'
import { useConfirm } from '@/stores/confirm'

const c = useConfirm()
</script>

<template>
  <FormModal
    :title="c.spec?.title ?? ''"
    :open="!!c.spec"
    :submit-text="c.spec?.verb"
    :danger="c.spec?.danger"
    data-test="confirm"
    @close="c.done(false)"
    @submit="c.done(true)"
  >
    <p v-if="c.spec?.body" class="small mb-0">{{ c.spec.body }}</p>
  </FormModal>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProcessingInfo } from '@/api/schemas'
import ModalShell from '@/components/ModalShell.vue'
import ProfilesEditor from '@/components/ProfilesEditor.vue'

// the processing profiles on top of the dialog that picks one (ProcessingPicker's Manage
// profiles): closing it gives back the profile saved last, to be picked
const props = defineProps<{ open: boolean; info?: ProcessingInfo; globalOnly?: boolean }>()
const emit = defineEmits<{ close: [id?: number] }>()
const last = ref<number>()
const { t } = useI18n()
watch(
  () => props.open,
  (o) => {
    if (o) last.value = undefined
  }
)
</script>

<template>
  <!-- out of the dialog it's opened from: its forms aren't inside that one's form -->
  <Teleport to="body">
    <ModalShell
      :title="t('profiles.title')"
      :open="open"
      size="lg"
      dismissable
      data-test="profiles-dialog"
      @close="emit('close', last)"
    >
      <ProfilesEditor
        :info="info"
        :global-only="globalOnly"
        @saved="(id) => (last = id)"
        @navigate="emit('close')"
      />
    </ModalShell>
  </Teleport>
</template>

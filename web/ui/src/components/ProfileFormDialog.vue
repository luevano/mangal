<script setup lang="ts">
import { ref, watch } from 'vue'
import { errorMessage } from '@/api/errors'
import type { Processing, ProcessingInfo, ProcessingProfile } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import HelpText from '@/components/HelpText.vue'
import ProcessingFields from '@/components/ProcessingFields.vue'
import { useProfiles } from '@/stores/profiles'
import { useStatus } from '@/stores/status'

// a processing profile's form: its name, global (an admin's, when adding) and its steps;
// saved: the profile
const props = defineProps<{
  open: boolean
  profile?: ProcessingProfile
  info?: ProcessingInfo
  globalOnly?: boolean
}>()
const emit = defineEmits<{ close: []; saved: [p: ProcessingProfile] }>()
const profiles = useProfiles()
const st = useStatus()

const name = ref('')
const global = ref(false)
const processing = ref<Processing>({})
const error = ref('')
const busy = ref(false)
watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = props.profile?.name ?? ''
    global.value = props.profile?.global ?? !!props.globalOnly
    processing.value = { ...(props.profile?.processing ?? {}) }
    error.value = ''
  },
  { immediate: true }
)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const p = props.profile
      ? await profiles.save(props.profile.id, name.value.trim(), processing.value)
      : await profiles.add(name.value.trim(), processing.value, global.value)
    emit('saved', p)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <FormModal
    :title="profile ? `Edit ${profile.name}` : 'New processing profile'"
    :open="open"
    submit-text="Save"
    :disabled="!name.trim()"
    :busy="busy"
    size="lg"
    data-test="profile-form"
    @close="emit('close')"
    @submit="submit"
  >
    <div class="d-flex flex-wrap align-items-center gap-3 mb-3">
      <input
        v-model="name"
        class="form-control form-control-sm w-auto"
        placeholder="name"
        aria-label="Name"
        data-test="profile-name"
      />
      <div v-if="!profile && st.canAdmin() && !globalOnly" class="form-check mb-0">
        <input
          id="pf-global"
          v-model="global"
          class="form-check-input"
          type="checkbox"
          data-test="profile-global-box"
        />
        <label class="form-check-label small" for="pf-global">Global</label>
      </div>
    </div>
    <HelpText v-if="!profile" class="mt-0 mb-2">{{
      global ? 'Everyone can pick it, an admin changes it.' : 'Only you see it.'
    }}</HelpText>
    <HelpText v-else-if="profile.used_by?.length || profile.default" class="mt-0 mb-2"
      >Whoever uses it gets the new steps.</HelpText
    >
    <ProcessingFields v-model="processing" :info="info" id-prefix="pf" />
    <div v-if="error" class="text-danger small mt-2">{{ error }}</div>
  </FormModal>
</template>

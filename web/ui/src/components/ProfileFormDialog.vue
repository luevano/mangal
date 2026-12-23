<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { Processing, ProcessingInfo, ProcessingProfile } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import HelpText from '@/components/HelpText.vue'
import ProcessingFields from '@/components/ProcessingFields.vue'
import { useProfiles, type ProfileOwner } from '@/stores/profiles'
import { useStatus } from '@/stores/status'

// a processing profile's form: its name, global (an admin's), its owner (a manager gives a
// user's own or one without an owner to someone) and its steps; saved: the profile
const props = defineProps<{
  open: boolean
  profile?: ProcessingProfile
  info?: ProcessingInfo
  globalOnly?: boolean
}>()
const emit = defineEmits<{ close: []; saved: [p: ProcessingProfile] }>()
const profiles = useProfiles()
const { t } = useI18n()
const st = useStatus()

const name = ref('')
const global = ref(false)
const owner = ref('')
// a global one is an admin's to give away
const canGive = computed(
  () =>
    !!props.profile &&
    !props.globalOnly &&
    st.allows('PUT /v1/library/processing/profiles/{id}') &&
    (!props.profile.global || st.canAdmin())
)
// the users to pick from (only an admin may list them; a manager types the name)
const users = ref<string[]>([])
const processing = ref<Processing>({})
const error = ref('')
const busy = ref(false)
watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = props.profile?.name ?? ''
    global.value = props.profile?.global ?? !!props.globalOnly
    owner.value = props.profile?.owner ?? ''
    if (props.profile && st.canAdmin() && !users.value.length)
      ok(client.GET('/v1/users'))
        .then((l) => (users.value = l.map((u) => u.name)))
        .catch(() => {})
    processing.value = { ...(props.profile?.processing ?? {}) }
    error.value = ''
  },
  { immediate: true }
)

// the owner change asked for, none when it stays whose it is
function ownerChange(): ProfileOwner | undefined {
  const p = props.profile
  if (!p || !canGive.value) return undefined
  if (global.value) return p.global ? undefined : { global: true }
  const name = owner.value.trim()
  if (!name) return undefined
  const same = !p.global && !p.ownerless && name.toLowerCase() === p.owner?.toLowerCase()
  return same ? undefined : { owner: name }
}

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const p = props.profile
      ? await profiles.save(props.profile.id, name.value.trim(), processing.value, ownerChange())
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
    :title="
      profile ? t('profiles.form.edit_title', { name: profile.name }) : t('profiles.form.new_title')
    "
    :open="open"
    :submit-text="t('plan.verb.save')"
    :disabled="!name.trim()"
    :busy="busy"
    size="medium"
    data-test="profile-form"
    @close="emit('close')"
    @submit="submit"
  >
    <div class="d-flex flex-wrap align-items-center gap-3 mb-3">
      <input
        v-model="name"
        class="form-control form-control-sm w-auto"
        :placeholder="t('profiles.form.name_placeholder')"
        :aria-label="t('profiles.form.name')"
        data-test="profile-name"
      />
      <div v-if="!profile && st.canAdmin() && !globalOnly" class="form-check form-switch mb-0">
        <input
          id="pf-global"
          v-model="global"
          class="form-check-input"
          type="checkbox"
          data-test="profile-global-box"
          role="switch"
        />
        <label class="form-check-label small" for="pf-global">{{
          t('profiles.form.global')
        }}</label>
      </div>
    </div>
    <div
      v-if="canGive"
      class="d-flex flex-wrap align-items-center gap-2 mb-2"
      data-test="profile-owner-field"
    >
      <label class="small" for="pf-owner">{{ t('profiles.form.owner') }}</label>
      <input
        id="pf-owner"
        v-model="owner"
        class="form-control form-control-sm w-auto"
        :placeholder="t('profiles.form.owner_placeholder')"
        list="pf-users"
        :disabled="global"
        data-test="profile-owner-input"
      />
      <datalist id="pf-users">
        <option v-for="u in users" :key="u" :value="u" />
      </datalist>
      <div v-if="st.canAdmin()" class="form-check mb-0">
        <input
          id="pf-owner-global"
          v-model="global"
          class="form-check-input"
          type="checkbox"
          data-test="profile-owner-global"
        />
        <label class="form-check-label small" for="pf-owner-global">{{
          t('profiles.form.global')
        }}</label>
      </div>
    </div>
    <HelpText v-if="profile?.ownerless" class="mt-0 mb-2" data-test="profile-ownerless-help">{{
      t('profiles.form.ownerless_help')
    }}</HelpText>
    <HelpText v-if="!profile" class="mt-0 mb-2">{{
      global ? t('profiles.form.global_help') : t('profiles.form.own_help')
    }}</HelpText>
    <HelpText v-else-if="profile.used_by?.length || profile.default" class="mt-0 mb-2">{{
      t('profiles.form.used_help')
    }}</HelpText>
    <ProcessingFields v-model="processing" :info="info" id-prefix="pf" />
    <div v-if="error" class="text-danger small mt-2">{{ error }}</div>
  </FormModal>
</template>

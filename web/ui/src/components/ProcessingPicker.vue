<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { errorMessage } from '@/api/errors'
import type { Memory, Processing, ProcessingInfo } from '@/api/schemas'
import HelpText from '@/components/HelpText.vue'
import InfoTip from '@/components/InfoTip.vue'
import ProcessingFields from '@/components/ProcessingFields.vue'
import ProfileOwnerBadge from '@/components/ProfileOwnerBadge.vue'
import ProfilesDialog from '@/components/ProfilesDialog.vue'
import SettingLink from '@/components/SettingLink.vue'
import {
  memoryNote,
  missingUpscaler,
  resolve,
  stepBadges,
  type ProcessingChoice,
  type ProcessingPick
} from '@/composables/processing'
import { upscalerNames } from '@/composables/versions'
import { useProfiles } from '@/stores/profiles'
import { useStatus } from '@/stores/status'

// the one way to pick a processing (ui-decisions.md "Processing picker"): none, the manga's,
// the server's default, a profile (global ones, the login's own, a manager's other users' and
// those without an owner, grouped; a deleted one said so) or its own steps
// (Custom: the fields, "Save as profile"); under it what it does as badges. "Manage profiles"
// opens the profiles on top of the dialog it's in, and comes back with the one saved picked.
const model = defineModel<ProcessingChoice>({ required: true })
const props = withDefaults(
  defineProps<{
    idPrefix: string
    info?: ProcessingInfo
    // the manga's processing in effect and its profile's name (the versions' effective)
    manga?: Processing
    mangaProfile?: string
    // the options offered (profiles: every profile), in this order
    choices?: ProcessingPick[]
    // only the global profiles (the server's default)
    globalOnly?: boolean
    noneLabel?: string
    // the server's memory estimate of the picked steps for the chapters (useMemoryEstimate)
    memory?: Memory
  }>(),
  {
    choices: () => ['none', 'manga', 'default', 'profile', 'custom'],
    noneLabel: 'None',
    manga: undefined,
    mangaProfile: undefined,
    info: undefined,
    memory: undefined
  }
)

const st = useStatus()
const profiles = useProfiles()
void profiles.load()
const offered = (p: ProcessingPick) => props.choices.includes(p)
const globals = computed(() => profiles.global)
const mine = computed(() => (props.globalOnly ? [] : profiles.mine))
const others = computed(() => (props.globalOnly ? [] : profiles.others))
const canAdd = computed(() => st.allows('POST /v1/library/processing/profiles'))
const canGlobal = computed(() => st.canAdmin())

const value = computed(() =>
  model.value.pick === 'profile' ? `profile:${model.value.profile}` : model.value.pick
)
function pick(v: string) {
  if (v.startsWith('profile:')) model.value = { pick: 'profile', profile: Number(v.slice(8)) }
  else if (v === 'custom')
    model.value = {
      pick: 'custom',
      custom: model.value.custom ?? { ...resolved.value, profile: undefined }
    }
  else model.value = { pick: v as ProcessingPick, custom: model.value.custom }
}
const custom = computed({
  get: () => model.value.custom ?? {},
  set: (p: Processing) => (model.value = { pick: 'custom', custom: p })
})

const resolved = computed(() =>
  resolve(model.value, {
    manga: props.manga,
    default: props.info?.default,
    profiles: profiles.list
  })
)
const badges = computed(() => stepBadges(resolved.value))
const profile = computed(() =>
  model.value.pick === 'profile' ? profiles.get(model.value.profile!) : undefined
)
// a profile id that isn't there (removed behind its back): its downloads fail
const deleted = computed(
  () => model.value.pick === 'profile' && profiles.loaded && !profile.value
)
const memoryText = computed(() => memoryNote(resolved.value, props.memory))
const missing = computed(() => missingUpscaler(resolved.value, props.info?.upscalers))
const label = (p?: Processing, name?: string) =>
  `${name ? `${name}: ` : ''}${stepBadges(p).join(', ') || 'nothing'}`

// Custom → a profile of its own (or global, for an admin), then picked
const saving = ref(false)
const name = ref('')
const asGlobal = ref(false)
const error = ref('')
watch(
  () => model.value.pick,
  () => {
    saving.value = false
    error.value = ''
  }
)
async function saveAs() {
  error.value = ''
  try {
    const p = await profiles.add(name.value.trim(), custom.value, asGlobal.value)
    model.value = { pick: 'profile', profile: p.id }
    name.value = ''
  } catch (e) {
    error.value = errorMessage(e)
  }
}

const managing = ref(false)
function managed(id?: number) {
  managing.value = false
  if (id && (!props.globalOnly || profiles.get(id)?.global))
    model.value = { pick: 'profile', profile: id }
}
</script>

<template>
  <div data-test="processing-picker">
    <div class="d-flex flex-wrap align-items-center gap-2">
      <select
        :id="`${idPrefix}-pick`"
        :value="value"
        class="form-select form-select-sm w-auto mw-100"
        data-test="processing-pick"
        @change="pick(($event.target as HTMLSelectElement).value)"
      >
        <option v-if="offered('none')" value="none">{{ noneLabel }}</option>
        <option v-if="offered('manga')" value="manga">
          This manga's ({{ label(manga, mangaProfile) }})
        </option>
        <option v-if="offered('default')" value="default">
          Server default ({{ label(info?.default, info?.default_profile) }})
        </option>
        <template v-if="offered('profile')">
          <optgroup v-if="globals.length" label="Global profiles">
            <option v-for="p in globals" :key="p.id" :value="`profile:${p.id}`">
              {{ p.name }}
            </option>
          </optgroup>
          <optgroup v-if="mine.length" label="My profiles">
            <option v-for="p in mine" :key="p.id" :value="`profile:${p.id}`">{{ p.name }}</option>
          </optgroup>
          <optgroup v-if="others.length" label="Other users' profiles">
            <option v-for="p in others" :key="p.id" :value="`profile:${p.id}`">
              {{ p.name }} · {{ p.ownerless ? 'no owner' : p.owner }}
            </option>
          </optgroup>
          <option v-if="deleted" :value="value" disabled>Deleted profile</option>
        </template>
        <option v-if="offered('custom')" value="custom">Custom steps</option>
      </select>
      <button
        v-if="offered('profile')"
        type="button"
        class="btn btn-outline-secondary btn-sm opens"
        data-test="processing-manage"
        @click="managing = true"
      >
        Manage profiles
      </button>
    </div>
    <div class="d-flex flex-wrap align-items-center gap-1 small mt-1" data-test="processing-steps">
      <template v-if="profile">
        <span class="fw-semibold">{{ profile.name }}</span>
        <ProfileOwnerBadge :profile="profile" />
      </template>
      <span v-else-if="deleted" class="text-danger" data-test="profile-deleted"
        ><i class="bi bi-exclamation-triangle" /> Deleted profile: its downloads fail, pick another
        processing</span
      >
      <span
        v-for="b in badges"
        :key="b"
        class="badge text-bg-secondary"
        data-test="processing-step"
        >{{ b }}</span
      >
      <InfoTip v-if="memoryText" :text="memoryText" data-test="processing-memory" />
      <span v-if="!badges.length && !deleted" class="text-secondary">nothing to do</span>
    </div>
    <div
      v-if="missing && model.pick !== 'custom'"
      class="small text-danger mt-1 d-flex flex-wrap align-items-center gap-2"
      data-test="processing-missing"
    >
      <span
        ><i class="bi bi-exclamation-triangle" /> Needs
        {{ upscalerNames[missing.tool] ?? missing.tool }}, not set up on the server</span
      >
      <SettingLink v-if="st.allows('PUT /v1/config/{key}')" :setting="missing.key"
        >Set up {{ upscalerNames[missing.tool] ?? missing.tool }}</SettingLink
      >
      <HelpText v-else class="mt-0">Ask an admin to set {{ missing.key }} (mangal.toml)</HelpText>
    </div>
    <div v-if="model.pick === 'custom'" class="mt-2 ps-3 border-start">
      <ProcessingFields v-model="custom" :info="info" :id-prefix="idPrefix" />
      <template v-if="canAdd && offered('profile')">
        <button
          v-if="!saving"
          type="button"
          class="btn btn-outline-secondary btn-sm opens"
          data-test="processing-save-as"
          @click="saving = true"
        >
          Save as profile
        </button>
        <div
          v-else
          class="d-flex flex-wrap align-items-center gap-2"
          data-test="processing-save-form"
        >
          <input
            v-model="name"
            class="form-control form-control-sm w-auto"
            placeholder="profile name"
            aria-label="Profile name"
            data-test="processing-save-name"
            @keydown.enter.prevent="name.trim() && saveAs()"
          />
          <div v-if="canGlobal" class="form-check mb-0">
            <input
              :id="`${idPrefix}-global`"
              v-model="asGlobal"
              class="form-check-input"
              type="checkbox"
            />
            <label class="form-check-label small" :for="`${idPrefix}-global`">Global</label>
          </div>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="!name.trim()"
            data-test="processing-save"
            @click="saveAs"
          >
            Save
          </button>
          <button type="button" class="btn btn-outline-secondary btn-sm" @click="saving = false">
            Cancel
          </button>
        </div>
        <div v-if="error" class="text-danger small mt-1">{{ error }}</div>
      </template>
    </div>
    <ProfilesDialog :open="managing" :info="info" :global-only="globalOnly" @close="managed" />
  </div>
</template>

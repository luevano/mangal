<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { errorMessage } from '@/api/errors'
import type { ProcessingInfo, ProcessingProfile } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import MangaChip from '@/components/MangaChip.vue'
import ProfileFormDialog from '@/components/ProfileFormDialog.vue'
import ProfileOwnerBadge from '@/components/ProfileOwnerBadge.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { stepBadges } from '@/composables/processing'
import { useConfirm } from '@/stores/confirm'
import { useProfiles } from '@/stores/profiles'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'

const { t } = useI18n()
// the setting a profile is the server's default by
const defaultKey = 'download.process.profile'

// the processing profiles (the profiles page, the picker's Manage dialog): a row each
// (name, whose, the default, its steps; the mangas using it under it), New, Edit (and give
// it to someone) and Remove as the login may; saved: the profile added or changed
const props = defineProps<{ info?: ProcessingInfo; globalOnly?: boolean }>()
const emit = defineEmits<{ saved: [id: number]; navigate: [] }>()
const profiles = useProfiles()
const st = useStatus()
void profiles.load()

const shown = computed(() => (props.globalOnly ? profiles.global : profiles.list))
const canAdd = computed(() => st.allows('POST /v1/library/processing/profiles'))
// a global one is an admin's to change
const canChange = (p: ProcessingProfile) =>
  p.global ? st.canAdmin() : st.allows('PUT /v1/library/processing/profiles/{id}')

const editing = ref<ProcessingProfile>()
const formOpen = ref(false)
function edit(p?: ProcessingProfile) {
  editing.value = p
  formOpen.value = true
}
function saved(p: ProcessingProfile) {
  formOpen.value = false
  emit('saved', p.id)
}
async function remove(p: ProcessingProfile) {
  if (
    !(await useConfirm().ask({
      title: t('profiles.remove_title', { name: p.name }),
      verb: t('plan.verb.remove'),
      danger: true
    }))
  )
    return
  try {
    await profiles.remove(p.id)
    useToasts().push('success', t('profiles.removed', { name: p.name }))
  } catch (e) {
    useToasts().push('danger', errorMessage(e))
  }
}
</script>

<template>
  <div data-test="profiles-editor">
    <div class="d-flex align-items-center gap-2 mb-2">
      <span class="small text-secondary">{{ t('profiles.count', { n: shown.length }) }}</span>
      <button
        v-if="canAdd"
        type="button"
        class="btn btn-primary btn-sm opens ms-auto"
        data-test="profile-new"
        @click="edit()"
      >
        {{ t('profiles.new') }}
      </button>
    </div>
    <LoadState
      :error="profiles.error"
      :empty="!shown.length"
      :empty-text="t('profiles.none')"
    />
    <PlanRows v-if="shown.length">
      <PlanRow v-for="p in shown" :key="p.id" :title="p.name" data-test="profile-row">
        <template #badges>
          <ProfileOwnerBadge :profile="p" />
          <span v-if="p.default" class="badge text-bg-success" :title="defaultKey"
            >{{ t('profiles.server_default') }}</span
          >
          <span v-for="b in stepBadges(p.processing)" :key="b" class="badge text-bg-secondary">{{
            b
          }}</span>
          <span v-if="!stepBadges(p.processing).length" class="text-secondary">{{ t('profiles.nothing') }}</span>
          <span v-if="canChange(p)" class="ms-2 d-inline-flex gap-1">
            <button
              type="button"
              class="btn btn-outline-secondary btn-sm py-0 opens"
              :data-test="`profile-edit-${p.id}`"
              @click="edit(p)"
            >
              {{ t('profiles.edit') }}
            </button>
            <button
              type="button"
              class="btn btn-outline-danger btn-sm py-0"
              :title="t('profiles.remove', { name: p.name })"
              :aria-label="t('profiles.remove', { name: p.name })"
              :data-test="`profile-remove-${p.id}`"
              @click="remove(p)"
            >
              <i class="bi bi-trash" />
            </button>
          </span>
        </template>
        <div v-if="p.used_by?.length" class="d-flex flex-wrap align-items-center gap-1">
          <span class="text-secondary">{{ t('profiles.used_by') }}</span>
          <MangaChip
            v-for="u in p.used_by"
            :id="u.manga"
            :key="u.manga"
            :title="u.title"
            @navigate="emit('navigate')"
          />
        </div>
      </PlanRow>
    </PlanRows>
    <ProfileFormDialog
      :open="formOpen"
      :profile="editing"
      :info="info"
      :global-only="globalOnly"
      @close="formOpen = false"
      @saved="saved"
    />
  </div>
</template>

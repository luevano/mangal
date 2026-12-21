<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, useId } from 'vue'
import type { ConfigEntry } from '@/api/schemas'
import { useProviders } from '@/stores/providers'
import SiteIcon from './SiteIcon.vue'
import { stateClass } from '@/composables/jobKinds'
const { t } = useI18n()

// a setting that lists provider ids (provider_ids, e.g. providers.disabled) as a switch per
// installed provider: on means unlisted (providers.disabled) or listed; listed ids that
// aren't installed stay, greyed, until dropped
const props = withDefaults(
  defineProps<{ entry: ConfigEntry; editable: boolean; on?: 'listed' | 'unlisted' }>(),
  { on: 'unlisted' }
)
const emit = defineEmits<{ change: [ids: string[]] }>()
const providers = useProviders()
const uid = useId()

// the value as stored: comma separated (an array too)
const ids = computed<string[]>(() => {
  const v = props.entry.value
  const items = Array.isArray(v) ? v.map(String) : typeof v === 'string' ? v.split(',') : []
  return items.map((s) => s.trim()).filter(Boolean)
})
const missing = computed(() => ids.value.filter((id) => !providers.get(id)))
const isOn = (id: string) => ids.value.includes(id) === (props.on === 'listed')

function toggle(id: string) {
  emit('change', ids.value.includes(id) ? ids.value.filter((i) => i !== id) : [...ids.value, id])
}
const drop = (id: string) =>
  emit(
    'change',
    ids.value.filter((i) => i !== id)
  )
</script>

<template>
  <div data-test="provider-toggles">
    <div v-if="providers.error" class="text-danger small">{{ providers.error }}</div>
    <p class="small text-secondary mb-1" data-test="toggles-meaning">
      {{ t(on === 'unlisted' ? 'app.toggles_unlisted' : 'app.toggles_listed', { key: entry.key }) }}
    </p>
    <ul class="list-group">
      <li
        v-for="p in providers.list"
        :key="p.id"
        class="list-group-item d-flex align-items-center gap-2 small"
        :data-test="`toggle-${p.id}`"
      >
        <div class="form-check form-switch mb-0">
          <input
            :id="`${uid}-${p.id}`"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :checked="isOn(p.id)"
            :disabled="!editable"
            @change="toggle(p.id)"
          />
          <label class="form-check-label" :for="`${uid}-${p.id}`"
            ><SiteIcon :provider="p.id" /> {{ p.name }}</label
          >
        </div>
        <span class="text-secondary ms-auto text-truncate">{{ p.id }}</span>
        <span
          v-if="on === 'unlisted'"
          class="badge"
          :class="isOn(p.id) ? stateClass.on : stateClass.disabled"
          :data-test="`state-${p.id}`"
          >{{ t(isOn(p.id) ? 'app.toggle_enabled' : 'app.toggle_disabled') }}</span
        >
      </li>
      <li
        v-for="id in missing"
        :key="id"
        class="list-group-item d-flex align-items-center gap-2 small text-secondary"
        :data-test="`missing-${id}`"
      >
        <span>{{ id }}</span>
        <span class="fst-italic">{{ t('app.not_installed') }}</span>
        <button
          v-if="editable"
          type="button"
          class="btn btn-link btn-sm p-0 ms-auto text-secondary"
          :title="t('app.drop_from', { id, key: entry.key })"
          :aria-label="t('app.drop', { id })"
          :data-test="`drop-${id}`"
          @click="drop(id)"
        >
          <i class="bi bi-x-lg" />
        </button>
      </li>
    </ul>
  </div>
</template>

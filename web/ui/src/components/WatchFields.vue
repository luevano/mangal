<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import PickBox from '@/components/PickBox.vue'
import { useLoad } from '@/composables/useLoad'
import type { WatchOptions } from '@/composables/watchOptions'
import { useStatus } from '@/stores/status'

// how a new watch starts, wherever one is made (Watch, Add to library, Add a watch): checked
// from now or paused (optional: or none), the chapters it takes as done, its schedule and
// gaps, the server's defaults shown
const model = defineModel<WatchOptions>({ required: true })
const props = defineProps<{ optional?: boolean }>()
const { t } = useI18n()
const st = useStatus()
const id = useId()
const config = useLoad(
  () => (st.allows('GET /v1/config') ? ok(client.GET('/v1/config')) : Promise.resolve(undefined)),
  []
)
const setting = (key: string) => config.data.value?.find((e) => e.key === key)?.value
const schedule = computed(() => String(setting('watch.schedule') ?? ''))
const gaps = computed(() => model.value.gaps ?? setting('watch.gaps') === true)
const choices = computed(() => [
  ...(props.optional ? [{ value: '' as const, label: t('watches.options.none') }] : []),
  { value: 'started' as const, label: t('watches.options.started') },
  { value: 'paused' as const, label: t('watches.options.paused') }
])
const set = (o: Partial<WatchOptions>) => (model.value = { ...model.value, ...o })
const valueOf = (e: Event) => (e.target as HTMLInputElement).value
</script>

<template>
  <div>
    <div class="d-flex flex-wrap gap-1" role="radiogroup">
      <PickBox
        v-for="c in choices"
        :id="`${id}-${c.value || 'off'}`"
        :key="c.value"
        :group="id"
        :checked="model.watch === c.value"
        :data-test="`watch-${c.value || 'off'}`"
        @pick="set({ watch: c.value })"
        >{{ c.label }}</PickBox
      >
    </div>
    <UnfoldBox :open="!!model.watch"
      ><div class="row g-2 mt-1 small">
        <div class="col-sm-6">
          <label
            class="form-label mb-0"
            :for="`${id}-from`"
            :title="t('watches.options.from_tip')"
            >{{ t('watches.options.from') }}</label
          >
          <input
            :id="`${id}-from`"
            :value="model.from"
            type="number"
            step="any"
            class="form-control form-control-sm"
            :placeholder="t('watches.options.from_placeholder')"
            :title="t('watches.options.from_tip')"
            data-test="watch-from"
            @input="set({ from: valueOf($event) })"
          />
        </div>
        <div class="col-sm-6">
          <label class="form-label mb-0" :for="`${id}-schedule`">{{
            t('watches.options.schedule')
          }}</label>
          <input
            :id="`${id}-schedule`"
            :value="model.schedule"
            class="form-control form-control-sm"
            :placeholder="
              schedule
                ? t('watches.options.schedule_default', { schedule })
                : t('watches.options.schedule_placeholder')
            "
            :title="t('watches.options.schedule_tip')"
            data-test="watch-schedule"
            @input="set({ schedule: valueOf($event) })"
          />
        </div>
        <div class="col-12">
          <div class="form-check form-switch mb-0">
            <input
              :id="`${id}-gaps`"
              class="form-check-input"
              type="checkbox"
              role="switch"
              :checked="gaps"
              data-test="watch-gaps"
              @change="set({ gaps: ($event.target as HTMLInputElement).checked })"
            /><label class="form-check-label" :for="`${id}-gaps`">{{
              t('watches.options.gaps')
            }}</label>
          </div>
        </div>
      </div></UnfoldBox
    >
  </div>
</template>

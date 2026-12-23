<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Processing, ProcessingInfo } from '@/api/schemas'
import {
  pdfHelp,
  realesrganModels,
  repackFormatLabel,
  repackFormats,
  upscalerNames,
  upscalerScales
} from '@/composables/versions'
import HelpText from '@/components/HelpText.vue'
import InfoTip from '@/components/InfoTip.vue'
import SettingLink from '@/components/SettingLink.vue'
import { useStatus } from '@/stores/status'

// a processing's own steps (MANGA-102, MANGA-52; ProcessingPicker's Custom, a profile's
// editor): upscale, split (where, which direction), WebP, format; the upscalers not set up
// on the server are disabled, with a link to their setting
const { t } = useI18n()
const model = defineModel<Processing>({ required: true })
const props = defineProps<{ info?: ProcessingInfo; idPrefix: string; noFormat?: boolean }>()

function set(patch: Partial<Processing>) {
  model.value = { ...model.value, ...patch }
}
const up = computed(() => model.value?.upscale)
// the upscalers to set up: a link to their tools.* setting (or who to ask)
const notReady = computed(() => (props.info?.upscalers ?? []).filter((u) => !u.ready))
const canConfig = computed(() => useStatus().allows('PUT /v1/config/{key}'))
function setTool(tool: string) {
  set({
    upscale: tool
      ? { tool, scale: 2, ...(tool === 'realesrgan' ? { model: realesrganModels[0] } : {}) }
      : undefined
  })
}
function setUpscale(patch: Partial<NonNullable<Processing['upscale']>>) {
  const u = { ...up.value!, ...patch }
  const scales = upscalerScales(u.tool, u.model ?? realesrganModels[0]!)
  if (!scales.includes(u.scale ?? 2)) u.scale = scales.includes(2) ? 2 : scales[0]
  set({ upscale: u })
}
</script>

<template>
  <div data-test="processing-fields">
    <template v-if="model">
      <div class="d-flex align-items-center gap-2 small flex-wrap mb-1">
        <label :for="`${idPrefix}-upscale`">{{ t('processing.fields.upscale') }}</label>
        <select
          :id="`${idPrefix}-upscale`"
          :value="up?.tool ?? ''"
          class="form-select form-select-sm w-auto"
          data-test="processing-upscale"
          @change="setTool(($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('processing.fields.no') }}</option>
          <option
            v-for="u in info?.upscalers ?? []"
            :key="u.tool"
            :value="u.tool"
            :disabled="!u.ready && up?.tool !== u.tool"
          >
            {{
              u.ready
                ? (upscalerNames[u.tool] ?? u.tool)
                : t('processing.fields.not_set_up', { name: upscalerNames[u.tool] ?? u.tool })
            }}
          </option>
        </select>
        <template v-if="up">
          <select
            v-if="up.tool === 'realesrgan'"
            :value="up.model"
            class="form-select form-select-sm w-auto"
            :title="t('processing.fields.model')"
            @change="setUpscale({ model: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="m in realesrganModels" :key="m" :value="m">{{ m }}</option>
          </select>
          <select
            :value="up.scale ?? 2"
            class="form-select form-select-sm w-auto"
            :title="t('processing.fields.scale')"
            data-test="processing-scale"
            @change="setUpscale({ scale: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option
              v-for="n in upscalerScales(up.tool, up.model ?? realesrganModels[0]!)"
              :key="n"
              :value="n"
            >
              {{ t('processing.fields.scale_n', { n }) }}
            </option>
          </select>
          <select
            v-if="up.tool === 'waifu2x'"
            :value="up.noise ?? 0"
            class="form-select form-select-sm w-auto"
            :title="t('processing.fields.denoise_level')"
            data-test="processing-noise"
            @change="setUpscale({ noise: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option :value="-1">{{ t('processing.fields.no_denoise') }}</option>
            <option v-for="n in [0, 1, 2, 3]" :key="n" :value="n">
              {{ t('processing.fields.denoise', { n }) }}
            </option>
          </select>
        </template>
      </div>
      <UnfoldBox :open="notReady.length > 0"
        ><div class="d-flex flex-wrap gap-2 align-items-center mb-2" data-test="upscaler-setup">
          <template v-for="u in notReady" :key="u.tool">
            <SettingLink v-if="canConfig" :setting="u.key">{{
              t('processing.fields.set_up', { tool: upscalerNames[u.tool] ?? u.tool })
            }}</SettingLink>
            <HelpText v-else class="mt-0">{{
              t('processing.fields.ask_admin', {
                tool: upscalerNames[u.tool] ?? u.tool,
                key: u.key
              })
            }}</HelpText>
            <InfoTip v-if="u.error" :text="u.error" />
          </template></div
      ></UnfoldBox>
      <div class="form-check form-switch mb-1">
        <input
          :id="`${idPrefix}-split`"
          :checked="!!model.split"
          class="form-check-input"
          type="checkbox"
          data-test="processing-split"
          @change="set({ split: ($event.target as HTMLInputElement).checked || undefined })"
          role="switch"
        />
        <label class="form-check-label" :for="`${idPrefix}-split`">{{
          t('processing.fields.split')
        }}</label>
        <HelpText class="mt-0">{{ t('processing.fields.split_help') }}</HelpText>
      </div>
      <UnfoldBox :open="!!model.split"
        ><div class="ms-4 mb-1 d-flex flex-wrap gap-2">
          <select
            :value="model.split_mode ?? ''"
            class="form-select form-select-sm w-auto"
            :title="t('processing.fields.split_where')"
            data-test="processing-split-mode"
            @change="set({ split_mode: ($event.target as HTMLSelectElement).value || undefined })"
          >
            <option value="">{{ t('processing.fields.split_middle') }}</option>
            <option value="fold">{{ t('processing.fields.split_fold') }}</option>
          </select>
          <select
            :value="model.direction ?? ''"
            class="form-select form-select-sm w-auto"
            :title="t('processing.fields.direction_tip')"
            data-test="processing-direction"
            @change="set({ direction: ($event.target as HTMLSelectElement).value || undefined })"
          >
            <option value="">{{ t('processing.fields.direction_chapter') }}</option>
            <option value="rtl">{{ t('processing.fields.rtl') }}</option>
            <option value="ltr">{{ t('processing.fields.ltr') }}</option>
          </select>
        </div></UnfoldBox
      >
      <div class="form-check form-switch mb-1 d-flex align-items-center gap-2">
        <input
          :id="`${idPrefix}-webp`"
          :checked="!!model.webp"
          class="form-check-input"
          type="checkbox"
          data-test="processing-webp"
          @change="set({ webp: ($event.target as HTMLInputElement).checked || undefined })"
          role="switch"
        />
        <label class="form-check-label" :for="`${idPrefix}-webp`">{{
          t('processing.fields.webp')
        }}</label>
        <input
          v-if="model.webp"
          :value="model.quality || 90"
          type="number"
          min="1"
          max="100"
          class="form-control form-control-sm w-auto"
          :title="t('processing.fields.quality')"
          @change="set({ quality: Number(($event.target as HTMLInputElement).value) })"
        />
      </div>
      <div v-if="!noFormat" class="d-flex align-items-center gap-2 small mb-1">
        <label :for="`${idPrefix}-format`">{{ t('processing.fields.format') }}</label>
        <select
          :id="`${idPrefix}-format`"
          :value="model.format?.toUpperCase() || 'CBZ'"
          class="form-select form-select-sm w-auto"
          data-test="processing-format"
          @change="
            set({
              format:
                ($event.target as HTMLSelectElement).value === 'CBZ'
                  ? undefined
                  : ($event.target as HTMLSelectElement).value
            })
          "
        >
          <option v-for="f in repackFormats" :key="f" :value="f">{{ repackFormatLabel(f) }}</option>
        </select>
      </div>
      <UnfoldBox v-if="!noFormat" :open="model.format?.toUpperCase() === 'PDF'"
        ><HelpText class="mt-0 mb-1" data-test="processing-pdf-help">{{
          pdfHelp
        }}</HelpText></UnfoldBox
      >
      <HelpText v-if="up" class="mt-0 mb-1">{{ t('processing.fields.upscale_help') }}</HelpText>
    </template>
  </div>
</template>

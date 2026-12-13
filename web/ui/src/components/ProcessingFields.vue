<script setup lang="ts">
import { computed } from 'vue'
import type { Processing, ProcessingInfo } from '@/api/schemas'
import { processingSteps, realesrganModels, repackFormats, upscalerNames, upscalerScales } from '@/composables/versions'

// a manga's processing of new chapter downloads (MANGA-102, MANGA-52): the server's
// default (null) or its own steps; the upscalers not set up on the server are disabled
const model = defineModel<Processing | null>({ required: true })
const props = defineProps<{ info?: ProcessingInfo; idPrefix: string }>()

const own = computed(() => model.value !== null)
function setOwn(v: boolean) {
  model.value = v ? { ...(props.info?.default ?? {}) } : null
}
function set(patch: Partial<Processing>) {
  model.value = { ...(model.value ?? {}), ...patch }
}
const up = computed(() => model.value?.upscale)
function setTool(tool: string) {
  set({ upscale: tool ? { tool, scale: 2, ...(tool === 'realesrgan' ? { model: realesrganModels[0] } : {}) } : undefined })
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
    <select :id="`${idPrefix}-mode`" :value="own ? 'own' : ''" class="form-select form-select-sm w-auto mb-2" data-test="processing-mode" @change="setOwn(($event.target as HTMLSelectElement).value === 'own')">
      <option value="">server default ({{ processingSteps(info?.default) }})</option>
      <option value="own">its own steps</option>
    </select>
    <template v-if="model">
      <div class="d-flex align-items-center gap-2 small flex-wrap mb-1">
        <label :for="`${idPrefix}-upscale`">Upscale</label>
        <select :id="`${idPrefix}-upscale`" :value="up?.tool ?? ''" class="form-select form-select-sm w-auto" data-test="processing-upscale" @change="setTool(($event.target as HTMLSelectElement).value)">
          <option value="">no</option>
          <option v-for="u in info?.upscalers ?? []" :key="u.tool" :value="u.tool" :disabled="!u.ready && up?.tool !== u.tool">
            {{ upscalerNames[u.tool] ?? u.tool }}{{ u.ready ? '' : u.error ? ' (not found: see its setting)' : ` (not set up: ${u.key} in the server's mangal.toml)` }}
          </option>
        </select>
        <template v-if="up">
          <select v-if="up.tool === 'realesrgan'" :value="up.model" class="form-select form-select-sm w-auto" title="Model" @change="setUpscale({ model: ($event.target as HTMLSelectElement).value })">
            <option v-for="m in realesrganModels" :key="m" :value="m">{{ m }}</option>
          </select>
          <select :value="up.scale ?? 2" class="form-select form-select-sm w-auto" title="Scale" @change="setUpscale({ scale: Number(($event.target as HTMLSelectElement).value) })">
            <option v-for="n in upscalerScales(up.tool, up.model ?? realesrganModels[0]!)" :key="n" :value="n">{{ n }}×</option>
          </select>
          <select v-if="up.tool === 'waifu2x'" :value="up.noise ?? 0" class="form-select form-select-sm w-auto" title="Denoise level" @change="setUpscale({ noise: Number(($event.target as HTMLSelectElement).value) })">
            <option :value="-1">no denoise</option>
            <option v-for="n in [0, 1, 2, 3]" :key="n" :value="n">denoise {{ n }}</option>
          </select>
        </template>
      </div>
      <div class="form-check mb-1">
        <input :id="`${idPrefix}-split`" :checked="!!model.split" class="form-check-input" type="checkbox" data-test="processing-split" @change="set({ split: ($event.target as HTMLInputElement).checked || undefined })" />
        <label class="form-check-label" :for="`${idPrefix}-split`">Split double pages (only pages wider than tall: webtoon strips never are) in two, in the chapter's reading direction</label>
      </div>
      <div v-if="model.split" class="ms-4 mb-1">
        <select :value="model.split_mode ?? ''" class="form-select form-select-sm w-auto" title="Where a double page is cut" data-test="processing-split-mode" @change="set({ split_mode: ($event.target as HTMLSelectElement).value || undefined })">
          <option value="">Cut in the middle</option>
          <option value="fold">Cut at the fold (the gutter found near the middle)</option>
        </select>
      </div>
      <div class="form-check mb-1 d-flex align-items-center gap-2">
        <input :id="`${idPrefix}-webp`" :checked="!!model.webp" class="form-check-input" type="checkbox" data-test="processing-webp" @change="set({ webp: ($event.target as HTMLInputElement).checked || undefined })" />
        <label class="form-check-label" :for="`${idPrefix}-webp`">Re-encode as WebP</label>
        <input v-if="model.webp" :value="model.quality || 90" type="number" min="1" max="100" class="form-control form-control-sm w-auto" title="Quality" @change="set({ quality: Number(($event.target as HTMLInputElement).value) })" />
      </div>
      <div class="d-flex align-items-center gap-2 small mb-1">
        <label :for="`${idPrefix}-format`">Format</label>
        <select :id="`${idPrefix}-format`" :value="model.format?.toUpperCase() || 'CBZ'" class="form-select form-select-sm w-auto" data-test="processing-format" @change="set({ format: ($event.target as HTMLSelectElement).value === 'CBZ' ? undefined : ($event.target as HTMLSelectElement).value })">
          <option v-for="f in repackFormats" :key="f" :value="f">{{ f }}{{ f === 'TAR' || f === 'TARGZ' ? ' (no ComicInfo.xml)' : '' }}</option>
        </select>
      </div>
    </template>
    <div class="small text-secondary">Each new chapter download is repacked with these steps into a new version, made the chapter's.</div>
  </div>
</template>

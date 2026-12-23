<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import HelpText from '@/components/HelpText.vue'
import PickBox from '@/components/PickBox.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { versionLabel } from '@/composables/versions'
import { base, chapterNumber, folderOf, type DeletePlan } from './types'

// deleting a library manga or one chapter (kind delete): what goes to the trash; a
// chapter with other versions: the one that takes its place, another pick or all of them
const props = defineProps<{ detail: DeletePlan }>()
const p = usePlan()
const { t } = useI18n()
const name = useProviders().name
const versions = computed(() => props.detail.Versions ?? [])
const takes = computed(() => props.detail.TakesOver ?? undefined)
// the dialog's own delete can be planned again with another pick (a fix's view can't)
const canChoose = computed(() => !!p.spec?.choice)
// a chapter whose file is gone (a scan kept it for its versions): nothing to trash
const fileGone = computed(
  () => !!props.detail.Download?.Gone && !props.detail.Download.Gone.startsWith('0001-')
)
const pick = computed(() => (props.detail.AllVersions ? 'all' : String(takes.value?.id ?? '')))
</script>

<template>
  <PlanRows>
    <PlanRow :manga="detail.Manga.ID" :slug="detail.Manga.Slug ?? ''" :title="detail.Manga.Title">
      <template #badges>
        <span v-if="detail.Missing" class="badge text-bg-warning">{{
          t('plan.delete.folder_gone')
        }}</span>
        <span
          v-else-if="detail.Download && takes"
          class="badge text-bg-info"
          data-test="delete-stays"
          >{{
            t('plan.delete.chapter_stays', { chapter: chapterNumber(detail.Download.Chapter) })
          }}</span
        >
        <span v-else-if="detail.Download" class="badge text-bg-danger">{{
          t('plan.delete.chapter_to_trash', { chapter: chapterNumber(detail.Download.Chapter) })
        }}</span>
        <span v-else class="badge text-bg-danger">{{
          t('plan.delete.chapters_to_trash', { n: detail.Chapters }, detail.Chapters)
        }}</span>
      </template>
      <template v-if="detail.Download">
        <PlanFact v-if="fileGone" :label="t('library.versions.file_gone')"
          ><FileChip :path="base(detail.Download.Path)" gone />
          <span class="badge text-bg-warning" data-test="delete-file-gone">{{
            t('library.versions.file_gone')
          }}</span></PlanFact
        >
        <PlanFact v-else :label="t('plan.delete.deletes')"
          ><FileChip :path="base(detail.Download.Path)" gone />
          <span class="text-secondary">{{ detail.Download.Format }}</span></PlanFact
        >
        <PlanFact
          v-if="versions.length"
          :label="t('plan.delete.takes_over')"
          data-test="delete-takeover"
        >
          <template v-if="canChoose">
            <PickBox
              v-for="v in versions"
              :key="v.id"
              group="delete-takeover"
              :checked="pick === String(v.id)"
              :disabled="p.step !== 'review'"
              :data-test="`delete-takeover-${v.id}`"
              @pick="p.choose({ version: v.id, all_versions: false })"
              >{{ versionLabel(v, name) }} ({{ v.format }})</PickBox
            >
            <PickBox
              group="delete-takeover"
              :checked="pick === 'all'"
              :disabled="p.step !== 'review'"
              data-test="delete-takeover-all"
              @pick="p.choose({ version: 0, all_versions: true })"
              >{{ t('plan.delete.none_all_versions') }}</PickBox
            >
          </template>
          <span v-else-if="takes" class="badge text-bg-info">{{ versionLabel(takes, name) }}</span>
          <span v-else class="badge text-bg-danger">{{ t('plan.none') }}</span>
          <FileChip v-if="takes" :path="`.versions/${takes.file}`" />
        </PlanFact>
        <HelpText v-if="takes && !detail.Picked" class="mb-1" data-test="delete-takeover-why">{{
          t('plan.delete.takeover_why')
        }}</HelpText>
        <PlanFact
          v-if="detail.AllVersions && versions.length"
          :label="t('plan.delete.also_deletes')"
        >
          <span v-for="v in versions" :key="v.id" class="badge text-bg-danger">{{
            versionLabel(v, name)
          }}</span>
        </PlanFact>
        <PlanFact v-else-if="takes && versions.length > 1" :label="t('plan.delete.stay')"
          ><span class="text-secondary">{{
            t('plan.delete.other_versions', versions.length - 1)
          }}</span></PlanFact
        >
      </template>
      <template v-else-if="!detail.Missing">
        <div v-if="detail.Manga.Dir">
          <FileChip :path="folderOf(detail.Manga)" gone />
          <span class="text-secondary ms-2">{{ t('plan.delete.whole_folder') }}</span>
        </div>
        <div v-if="versions.length" class="text-secondary" data-test="delete-manga-versions">
          {{ t('plan.delete.with_versions', versions.length) }}
        </div>
      </template>
    </PlanRow>
  </PlanRows>
  <div v-if="!detail.Missing" class="small text-secondary">
    {{ t('plan.delete.trash_brings_back') }}
  </div>
</template>

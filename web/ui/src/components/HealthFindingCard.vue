<script setup lang="ts">
import LevelBadge from '@/components/LevelBadge.vue'
import { computed, ref } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import GoToCard from '@/components/GoToCard.vue'
import type { HealthFinding } from '@/api/schemas'
import PagerNav from '@/components/PagerNav.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { usePager } from '@/composables/usePager'
import { applyLabel, choiceList, choiceLabel, stepLinks } from '@/composables/health'
import { change } from '@/api/changes'
import { usePlan } from '@/stores/plan'
import OriginDialog from '@/components/OriginDialog.vue'
import MangaChip from '@/components/MangaChip.vue'
import { useStatus } from '@/stores/status'
import { useI18n } from 'vue-i18n'
import { tCode } from '@/i18n'
import CodeText from '@/components/CodeText.vue'

// HealthFindingCard is a finding with its fix (the TUI's x and its choices) and, for a
// summary, its items, paged (the TUI's enter on a summary). Each button shows only with the
// permission for what it calls.
const props = defineProps<{ finding: HealthFinding; nested?: boolean }>()
const st = useStatus()
const emit = defineEmits<{
  fix: [f: HealthFinding, choice?: string]
  dismiss: [f: HealthFinding, undo: boolean]
}>()

const f = computed(() => props.finding)
const { t } = useI18n()
// the note from its code (the message: CodeText); the server's English for a code this UI doesn't know
const note = computed(() => tCode(f.value.fix.note_code, f.value.fix.note_args, f.value.fix.note))
const choices = computed(() => choiceList(f.value))
const choice = ref(choices.value[0])
const label = computed(() => applyLabel(f.value))
// a merge picks the manga to keep: each a reference (the API's refs), the suggested first
const keepRefs = computed(() =>
  f.value.fix.action?.kind === 'merge' && choices.value.length > 1
    ? choices.value.map(
        (c) => f.value.refs?.find((r) => String(r.id) === c) ?? { id: Number(c), slug: '' }
      )
    : []
)
const steps = computed(() => stepLinks(f.value))
// the subject's page: its manga, its watch, the trash (L6) or the upgrade page (L12)
const subjectTo = computed((): RouteLocationRaw | undefined => {
  const sub = f.value.subject
  if (sub.kind === 'manga' && sub.id)
    return {
      name: 'library-manga',
      params: { id: sub.id, slug: f.value.refs?.find((r) => r.id === sub.id)?.slug || undefined }
    }
  if (sub.kind === 'watch' && sub.id) return { name: 'watch', params: { id: sub.id } }
  if (f.value.check === 'L6') return { name: 'trash' }
  if (f.value.check === 'L12') return { name: 'upgrade' }
  return undefined
})
const open = ref(false)
const items = computed(() => (open.value ? f.value.items : undefined))
const pager = usePager(items, 50)

// L12's chapters without a provider manga id: their sites tell their manga (the Upgrade page
// has them by site); an item is a manga's of one provider (part), fixed by setting its
// provider manga from a search there (not chapters their site no longer has: those move)
const noSourceID = computed(
  () =>
    f.value.check === 'L12' &&
    f.value.subject.kind === 'manga' &&
    !!f.value.part &&
    !!f.value.fix?.steps?.some((a) => a.kind === 'origin')
)
const originOpen = ref(false)
function lookUpIDs() {
  if (noSourceID.value) {
    usePlan().open({
      title: t('health.card.look_up_title_of', {
        provider: f.value.part ?? '',
        title: f.value.subject.name ?? ''
      }),
      verb: t('plan.verb.look_up'),
      run: change('POST', '/library/ids', { manga: f.value.subject.id, providers: [f.value.part] })
    })
    return
  }
  usePlan().open({
    title: t('health.card.look_up_title'),
    verb: t('plan.verb.look_up'),
    run: change('POST', '/library/ids')
  })
}
</script>

<template>
  <div
    :class="nested ? 'border-top py-2' : 'card mb-2'"
    :data-test="nested ? 'finding-item' : 'finding'"
  >
    <div :class="[nested ? '' : 'card-body py-2', { 'opacity-50': f.dismissed }]">
      <GoToCard flat :title="f.subject.name ?? ''" :to="subjectTo" data-test="subject">
        <template #title>
          <span class="d-inline-flex flex-wrap gap-2 align-items-center">
            <LevelBadge :level="f.severity" />
            <span v-if="!nested" class="badge text-bg-dark">{{ f.check }}</span>
            <span class="fw-semibold">{{ f.subject.name }}</span>
            <span class="fw-normal"
              ><CodeText
                :code="f.message_code"
                :args="f.message_args"
                :english="f.message"
                :refs="f.refs"
              /><template v-if="f.message_code && f.dismissed_items">{{
                ' ' + t('health.dismissed_items', { n: f.dismissed_items })
              }}</template></span
            >
          </span>
        </template>
        <template #side>
          <template v-if="f.fix.action && st.allows('POST /v1/health/fix')">
            <span
              v-if="keepRefs.length"
              class="d-inline-flex flex-wrap gap-2 align-items-center small"
              role="radiogroup"
              :aria-label="t('health.card.manga_to_keep')"
              data-test="keep-refs"
            >
              <label
                v-for="(r, i) in keepRefs"
                :key="r.id"
                class="d-inline-flex gap-1 align-items-center"
              >
                <input
                  v-model="choice"
                  class="form-check-input mt-0"
                  type="radio"
                  :value="String(r.id)"
                />
                <i18n-t
                  :keypath="i === 0 ? 'health.fix.keep_suggested' : 'health.fix.keep'"
                  tag="span"
                  scope="global"
                >
                  <template #id><MangaChip v-bind="r" /></template>
                </i18n-t>
              </label>
            </span>
            <select
              v-else-if="choices.length > 1"
              v-model="choice"
              class="form-select form-select-sm w-auto"
              data-test="fix-choice"
              :title="
                f.fix.action.kind === 'merge'
                  ? t('health.card.manga_to_keep')
                  : t('health.card.id_to_bind')
              "
            >
              <option v-for="c in choices" :key="c" :value="c">{{ choiceLabel(f, c) }}</option>
            </select>
            <button
              class="btn btn-sm btn-outline-primary py-0"
              data-test="fix"
              :title="label"
              @click="emit('fix', f, choices.length > 1 ? choice : undefined)"
            >
              {{ label }}
            </button>
          </template>
          <button
            v-if="noSourceID && st.allows('POST /v1/library/mangas/{id}/origin')"
            class="opens btn btn-sm btn-outline-primary py-0"
            data-test="set-origin"
            :title="t('health.card.set_origin_title')"
            @click="originOpen = true"
          >
            {{ t('health.step.origin') }}
          </button>
          <button
            v-if="
              f.check === 'L12' &&
              (f.subject.kind !== 'manga' || noSourceID) &&
              st.allows('POST /v1/library/ids')
            "
            class="opens btn btn-sm btn-outline-primary py-0"
            data-test="look-up-ids"
            :title="t('health.card.look_up_ids_title')"
            @click="lookUpIDs"
          >
            {{ t('health.step.look_up_ids') }}
          </button>
          <button
            v-if="f.items?.length"
            class="btn btn-sm btn-outline-secondary py-0"
            data-test="items"
            @click="open = !open"
          >
            {{
              t(open ? 'health.card.hide_items' : 'health.card.list_items', { n: f.items.length })
            }}
          </button>
          <template v-if="st.allows('POST /v1/health/dismiss')">
            <button
              v-if="!f.dismissed"
              class="btn btn-sm btn-outline-secondary py-0"
              :title="t('health.card.dismiss_title')"
              @click="emit('dismiss', f, false)"
            >
              {{ t('health.card.dismiss') }}
            </button>
            <button
              v-else
              class="btn btn-sm btn-outline-secondary py-0"
              @click="emit('dismiss', f, true)"
            >
              {{ t('health.card.bring_back') }}
            </button>
          </template>
        </template>
      </GoToCard>
      <PlanRows v-if="f.details?.length" class="mt-1 mb-1" data-test="finding-details">
        <PlanRow v-for="(d, i) in f.details" :key="i">
          <template #title
            ><CodeText
              :code="f.detail_codes?.[i]?.code"
              :args="f.detail_codes?.[i]?.args"
              :english="d"
              :refs="f.refs"
          /></template>
        </PlanRow>
      </PlanRows>
      <div v-if="note" class="small text-secondary" data-test="fix-note">{{ note }}</div>
      <div v-if="steps.length" class="d-flex flex-wrap gap-2 mt-1" data-test="steps">
        <RouterLink
          v-for="s in steps"
          :key="s.label"
          :to="s.to"
          class="btn btn-outline-secondary btn-sm py-0"
          >{{ s.label }}</RouterLink
        >
      </div>
      <OriginDialog
        v-if="noSourceID"
        :open="originOpen"
        :manga="f.subject.id ?? 0"
        :title="f.subject.name ?? ''"
        :provider="f.part ?? ''"
        @close="originOpen = false"
      />
      <div v-if="items?.length" class="ms-3 mt-2">
        <HealthFindingCard
          v-for="it in pager.items.value"
          :key="it.key"
          :finding="it"
          nested
          @fix="(x, c) => emit('fix', x, c)"
          @dismiss="(x, u) => emit('dismiss', x, u)"
        />
        <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
      </div>
    </div>
  </div>
</template>

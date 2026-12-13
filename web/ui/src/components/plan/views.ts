import type { Component } from 'vue'
import AddPlan from './AddPlan.vue'
import ApprovePlan from './ApprovePlan.vue'
import BindPlan from './BindPlan.vue'
import CoverPlan from './CoverPlan.vue'
import DeletePlan from './DeletePlan.vue'
import EmptyTrashPlan from './EmptyTrashPlan.vue'
import FetchPlan from './FetchPlan.vue'
import ForgetPlan from './ForgetPlan.vue'
import HistoryClearPlan from './HistoryClearPlan.vue'
import LinkPlan from './LinkPlan.vue'
import MarkPlan from './MarkPlan.vue'
import MergePlan from './MergePlan.vue'
import MovePlan from './MovePlan.vue'
import RepackPlan from './RepackPlan.vue'
import UndoPlan from './UndoPlan.vue'
import VersionPlan from './VersionPlan.vue'

// each plan kind's view in the plan dialog, built from the plan's detail (never its text
// lines); xl for the list-heavy ones, props passed besides the detail
export interface PlanView {
  component: Component
  size?: 'lg' | 'xl'
  props?: Record<string, unknown>
}

export const planViews: Record<string, PlanView> = {
  add: { component: AddPlan },
  approve: { component: ApprovePlan },
  bind: { component: BindPlan },
  unbind: { component: BindPlan },
  cover: { component: CoverPlan },
  delete: { component: DeletePlan },
  'empty-trash': { component: EmptyTrashPlan },
  fill: { component: FetchPlan, size: 'xl' },
  'version-fetch': { component: FetchPlan, size: 'xl', props: { versions: true } },
  forget: { component: ForgetPlan },
  'history-clear': { component: HistoryClearPlan, size: 'xl' },
  link: { component: LinkPlan, size: 'xl' },
  mark: { component: MarkPlan, size: 'xl' },
  merge: { component: MergePlan, size: 'xl' },
  move: { component: MovePlan, size: 'xl' },
  repack: { component: RepackPlan, size: 'xl' },
  undo: { component: UndoPlan, size: 'xl' },
  version: { component: VersionPlan }
}

import type { ModalSize } from '@/components/ModalShell.vue'
import type { Component } from 'vue'
import AddPlan from './AddPlan.vue'
import ApprovePlan from './ApprovePlan.vue'
import BindPlan from './BindPlan.vue'
import CoverDeletePlan from './CoverDeletePlan.vue'
import CoverPlan from './CoverPlan.vue'
import DeletePlan from './DeletePlan.vue'
import EmptyTrashPlan from './EmptyTrashPlan.vue'
import FetchPlan from './FetchPlan.vue'
import ForgetPlan from './ForgetPlan.vue'
import HistoryClearPlan from './HistoryClearPlan.vue'
import LayoutPlan from './LayoutPlan.vue'
import LinkPlan from './LinkPlan.vue'
import MarkPlan from './MarkPlan.vue'
import MergePlan from './MergePlan.vue'
import MovePlan from './MovePlan.vue'
import RepackPlan from './RepackPlan.vue'
import UndoPlan from './UndoPlan.vue'
import VersionPlan from './VersionPlan.vue'
import BackupsPlan from './BackupsPlan.vue'
import DismissPickPlan from './DismissPickPlan.vue'
import HealthFixPlan from './HealthFixPlan.vue'
import IDLookupPlan from './IDLookupPlan.vue'
import MigratePlan from './MigratePlan.vue'
import OriginPlan from './OriginPlan.vue'
import RenamePlan from './RenamePlan.vue'
import RetitlePlan from './RetitlePlan.vue'
import SourcesPlan from './SourcesPlan.vue'
import UpgradePlan from './UpgradePlan.vue'

// each plan kind's view in the plan dialog, built from the plan's detail (never its text
// lines); xl for the list-heavy ones, props passed besides the detail
export interface PlanView {
  component: Component
  size?: ModalSize
  props?: Record<string, unknown>
}

export const planViews: Record<string, PlanView> = {
  add: { component: AddPlan },
  approve: { component: ApprovePlan },
  bind: { component: BindPlan },
  unbind: { component: BindPlan },
  cover: { component: CoverPlan },
  'cover-delete': { component: CoverDeletePlan },
  delete: { component: DeletePlan },
  'empty-trash': { component: EmptyTrashPlan },
  fill: { component: FetchPlan, size: 'large' },
  'download-missing': { component: FetchPlan, size: 'large' },
  'version-fetch': { component: FetchPlan, size: 'large', props: { versions: true } },
  forget: { component: ForgetPlan },
  'history-clear': { component: HistoryClearPlan, size: 'large' },
  layout: { component: LayoutPlan, size: 'large' },
  link: { component: LinkPlan, size: 'large' },
  mark: { component: MarkPlan, size: 'large' },
  merge: { component: MergePlan, size: 'large' },
  move: { component: MovePlan, size: 'large' },
  repack: { component: RepackPlan, size: 'large' },
  undo: { component: UndoPlan, size: 'large' },
  version: { component: VersionPlan },
  backups: { component: BackupsPlan, size: 'large' },
  'dismiss-pick': { component: DismissPickPlan },
  'id-lookup': { component: IDLookupPlan },
  migrate: { component: MigratePlan, size: 'large' },
  origin: { component: OriginPlan },
  rename: { component: RenamePlan, size: 'large' },
  retitle: { component: RetitlePlan, size: 'large' },
  sources: { component: SourcesPlan, size: 'large' },
  upgrade: { component: UpgradePlan, size: 'large' }
}

// a fix shows its change's view: it gets the registry (no import of it, a cycle)
planViews['health-fix'] = { component: HealthFixPlan, size: 'large', props: { views: planViews } }

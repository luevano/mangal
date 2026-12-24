<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import FilterBox from '@/components/FilterBox.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import SelectBox from '@/components/SelectBox.vue'
import { useSelection } from '@/composables/useSelection'
import SelectionBar from '@/components/SelectionBar.vue'
import TimeText from '@/components/TimeText.vue'
import LevelBadge from '@/components/LevelBadge.vue'
import { computed } from 'vue'
import client, { ok } from '@/api/client'
import type { Notification } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import SortTh from '@/components/SortTh.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { usePager } from '@/composables/usePager'
import { useTable, type Table } from '@/composables/useTable'
import { crumbs } from '@/stores/crumbs'
import {
  notificationTarget,
  notificationTo,
  useNotifications,
  type NotificationsPick
} from '@/stores/notifications'
import GoToRow from '@/components/GoToRow.vue'
import { useStatus } from '@/stores/status'
import { useConfirm } from '@/stores/confirm'

const { t } = useI18n()

crumbs(() => [{ title: t('notifications.title') }])
const st = useStatus()
const n = useNotifications()
const action = useAction()
// every one (the server keeps the last 500): sorted and filtered here, the text too
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/notifications')),
  [() => n.version]
)
const text = useQueryRef('text')
// the audience as the column says it: yours, or the server's for a group
const fromLabel = (a: string) =>
  a === 'yours' ? t('notifications.yours') : t('notifications.from_server', { audience: a })
const table: Table<Notification> = useTable(
  computed(() => data.value?.notifications),
  {
    at: { sort: (x) => x.at },
    level: { sort: (x) => x.level, filter: (x) => x.level },
    category: { sort: (x) => x.category, filter: (x) => x.category },
    text: { sort: (x) => x.text },
    from: { sort: (x) => x.audience, filter: (x) => x.audience, label: fromLabel },
    read: {
      sort: (x) => x.read,
      filter: (x) => (x.read ? 'read' : 'unread'),
      label: (v) => t(`notifications.${v}`)
    }
  },
  '',
  false,
  '-at',
  (x) => x.text.toLowerCase().includes(text.value.trim().toLowerCase())
)
const pager = usePager(table.rows, 100)
const canChange = computed(() => st.allows('POST /v1/notifications/mark'))

const sel = useSelection(table.rows, (x) => x.id)
const selected = sel.selected
const picked = (): NotificationsPick => ({ ids: [...selected.value] as number[] })

async function mark(pick: NotificationsPick, read: boolean) {
  if ((await action.run(() => n.mark(pick, read))) !== undefined) sel.clear()
}
async function clear(pick: NotificationsPick) {
  if ((await action.run(() => n.clear(pick))) !== undefined) sel.clear()
}
async function clearSelected() {
  const n = selected.value.size
  if (
    await useConfirm().ask({
      title: t('notifications.remove_n_title', n),
      verb: t('plan.verb.remove'),
      danger: true
    })
  )
    clear(picked())
}
async function clearAll() {
  if (
    await useConfirm().ask({
      title: t('notifications.remove_all_title'),
      verb: t('plan.verb.remove_all'),
      danger: true
    })
  )
    clear({ all: true })
}
</script>

<template>
  <div v-if="canChange" class="tool-row flex-wrap mb-2">
    <SelectionBar
      v-if="selected.size"
      :count="selected.size"
      :busy="action.busy.value"
      @mark="(unread) => mark(picked(), !unread)"
      @unselect="sel.clear()"
    >
      <button
        class="btn btn-sm btn-outline-danger"
        :disabled="action.busy.value"
        data-test="clear-selected"
        @click="clearSelected"
      >
        <i class="bi bi-trash me-1" />{{ t('notifications.remove') }}
      </button>
    </SelectionBar>
    <span class="me-auto" />
    <FilterBox
      v-model="text"
      fields="text"
      :table="table"
      :cols="[
        { col: 'read', title: t('notifications.column.read') },
        { col: 'level', title: t('notifications.column.level') },
        { col: 'category', title: t('notifications.column.about') },
        { col: 'from', title: t('notifications.column.from') }
      ]"
      data-test="text-filter"
    />
    <button
      class="btn btn-sm btn-outline-primary"
      :disabled="action.busy.value || !n.unread"
      data-test="mark-all-read"
      @click="mark({ all: true }, true)"
    >
      {{ t('notifications.mark_all_read') }}
    </button>
    <button
      class="opens btn btn-sm btn-outline-danger"
      :disabled="action.busy.value || !data?.notifications.length"
      data-test="clear-all"
      @click="clearAll"
    >
      {{ t('notifications.remove_all') }}
    </button>
  </div>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.notifications.length"
    :empty-text="t('notifications.none')"
  />
  <table v-if="data?.notifications.length" class="table table-sm" data-test="notifications">
    <thead>
      <tr>
        <th v-if="canChange" class="col-select">
          <SelectAllCheckbox :sel="sel" />
        </th>
        <SortTh :t="table" col="at">{{ t('notifications.column.when') }}</SortTh>
        <SortTh :t="table" col="level">{{ t('notifications.column.level') }}</SortTh>
        <SortTh :t="table" col="category" class="d-none d-sm-table-cell">{{
          t('notifications.column.about')
        }}</SortTh>
        <SortTh :t="table" col="text">{{ t('notifications.column.text') }}</SortTh>
        <SortTh :t="table" col="from" class="d-none d-md-table-cell">{{
          t('notifications.column.from')
        }}</SortTh>
        <SortTh :t="table" col="read" class="d-none d-md-table-cell">{{
          t('notifications.column.read')
        }}</SortTh>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow
        v-for="x in pager.items.value"
        :key="x.id"
        :to="notificationTo(x)"
        :label="t('notifications.go_to', { text: x.text, target: notificationTarget(x) })"
        :class="{
          'table-active': selected.has(x.id),
          'fw-semibold': !x.read,
          'text-secondary': x.subject?.gone
        }"
        data-test="notification"
      >
        <td v-if="canChange">
          <SelectBox data-test="select-notification" :sel="sel" :row="x" />
        </td>
        <td class="small text-nowrap"><TimeText :at="x.at" /></td>
        <td><LevelBadge :level="x.level" /></td>
        <td class="d-none d-sm-table-cell small">{{ x.category }}</td>
        <td class="text-break">
          {{ x.text
          }}<span v-if="x.subject?.gone" data-test="gone">{{ ' ' + t('notifications.gone') }}</span>
        </td>
        <td class="d-none d-md-table-cell small">{{ fromLabel(x.audience) }}</td>
        <td class="d-none d-md-table-cell small">
          {{ x.read ? t('notifications.read') : t('notifications.unread') }}
        </td>
      </GoToRow>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>

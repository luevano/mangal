<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import FilterBox from '@/components/FilterBox.vue'
import { useQueryRef } from '@/composables/useQueryRef'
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
import { notificationTarget, notificationTo, useNotifications, type NotificationsPick } from '@/stores/notifications'
import GoToRow from '@/components/GoToRow.vue'
import { useStatus } from '@/stores/status'
import { useConfirm } from '@/stores/confirm'

const { t } = useI18n()

crumbs(() => [{ title: 'Notifications' }])
const st = useStatus()
const n = useNotifications()
const action = useAction()
// every one (the server keeps the last 500): sorted and filtered here, the text too
const { data, loading, error } = useLoad(() => ok(client.GET('/v1/notifications')), [() => n.version])
const text = useQueryRef('text')
const shown = computed(() => {
  const q = text.value.trim().toLowerCase()
  const list = data.value?.notifications
  return q ? list?.filter((x) => x.text.toLowerCase().includes(q)) : list
})
// the audience as the column says it: yours, or the server's for a group
const fromLabel = (a: string) => (a === 'yours' ? 'yours' : `server: ${a}`)
const table: Table<Notification> = useTable(
  shown,
  {
    at: { sort: (x) => x.at },
    level: { sort: (x) => x.level, filter: (x) => x.level },
    category: { sort: (x) => x.category, filter: (x) => x.category },
    text: { sort: (x) => x.text },
    from: { sort: (x) => x.audience, filter: (x) => x.audience, label: fromLabel },
    read: { sort: (x) => x.read, filter: (x) => (x.read ? 'read' : 'unread') }
  },
  '',
  false,
  '-at'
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
async function clearAll() {
  if (await useConfirm().ask({ title: 'Remove every notification?', verb: t('plan.verb.remove_all'), danger: true })) clear({ all: true })
}
</script>

<template>
  <div v-if="canChange" class="d-flex flex-wrap align-items-center gap-2 mb-2">
    <SelectionBar v-if="selected.size" :count="selected.size" :busy="action.busy.value" @mark="(unread) => mark(picked(), !unread)" @unselect="sel.clear()">
      <button class="btn btn-sm btn-outline-danger py-0" :disabled="action.busy.value" data-test="clear-selected" @click="clear(picked())"><i class="bi bi-trash me-1" />Remove</button>
    </SelectionBar>
    <span class="me-auto" />
    <FilterBox v-model="text" fields="text" :table="table" :cols="[{ col: 'read', title: 'Read' }, { col: 'level', title: 'Level' }, { col: 'category', title: 'About' }, { col: 'from', title: 'From' }]" data-test="text-filter" />
    <button class="btn btn-sm btn-outline-primary" :disabled="action.busy.value || !n.unread" data-test="mark-all-read" @click="mark({ all: true }, true)">Mark all read</button>
    <button class="opens btn btn-sm btn-outline-danger" :disabled="action.busy.value || !data?.notifications.length" data-test="clear-all" @click="clearAll">Remove all</button>
  </div>
  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.notifications.length" empty-text="No notifications." />
  <table v-if="data?.notifications.length" class="table table-sm" data-test="notifications">
    <thead>
      <tr>
        <th v-if="canChange" class="col-select">
          <SelectAllCheckbox :sel="sel" />
        </th>
        <SortTh :t="table" col="at">When</SortTh>
        <SortTh :t="table" col="level">Level</SortTh>
        <SortTh :t="table" col="category" class="d-none d-sm-table-cell">About</SortTh>
        <SortTh :t="table" col="text">Text</SortTh>
        <SortTh :t="table" col="from" class="d-none d-md-table-cell">From</SortTh>
        <SortTh :t="table" col="read" class="d-none d-md-table-cell">Read</SortTh>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow v-for="x in pager.items.value" :key="x.id" :to="notificationTo(x)" :label="`${x.text}: go to ${notificationTarget(x)}`" :class="{ 'table-active': selected.has(x.id), 'fw-semibold': !x.read, 'text-secondary': x.subject?.gone }" data-test="notification">
        <td v-if="canChange"><input class="form-check-input" type="checkbox" data-test="select-notification" :checked="sel.has(x)" @change="sel.toggle(x)" /></td>
        <td class="small text-nowrap"><TimeText :at="x.at" /></td>
        <td><LevelBadge :level="x.level" /></td>
        <td class="d-none d-sm-table-cell small">{{ x.category }}</td>
        <td class="text-break">{{ x.text }}<span v-if="x.subject?.gone" data-test="gone"> (gone)</span></td>
        <td class="d-none d-md-table-cell small">{{ fromLabel(x.audience) }}</td>
        <td class="d-none d-md-table-cell small">{{ x.read ? 'read' : 'unread' }}</td>
      </GoToRow>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>

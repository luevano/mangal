<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import type { Notification } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import SortTh from '@/components/SortTh.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { usePager } from '@/composables/usePager'
import { useTable, type Table } from '@/composables/useTable'
import { date } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useNotifications, type NotificationsPick } from '@/stores/notifications'
import { useStatus } from '@/stores/status'
import { useConfirm } from '@/stores/confirm'

crumbs(() => [{ title: 'Notifications' }])
const st = useStatus()
const n = useNotifications()
const action = useAction()
// every one (the server keeps the last 500): sorted and filtered here, the text too
const { data, loading, error } = useLoad(() => ok(client.GET('/v1/notifications')), [() => n.version])
const text = ref('')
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

const selected = ref(new Set<number>())
const allSelected = computed(() => table.rows.value.length > 0 && table.rows.value.every((x) => selected.value.has(x.id)))
// the selection is of the rows shown: a filter drops the ones it hides
watch(table.rows, (rows) => {
  const shown = new Set(rows.map((x) => x.id))
  if ([...selected.value].some((id) => !shown.has(id))) selected.value = new Set([...selected.value].filter((id) => shown.has(id)))
})
function toggle(x: Notification) {
  const s = new Set(selected.value)
  if (!s.delete(x.id)) s.add(x.id)
  selected.value = s
}
function toggleAll() {
  selected.value = allSelected.value ? new Set() : new Set(table.rows.value.map((x) => x.id))
}
const picked = (): NotificationsPick => ({ ids: [...selected.value] })

async function mark(pick: NotificationsPick, read: boolean) {
  if ((await action.run(() => n.mark(pick, read))) !== undefined) selected.value = new Set()
}
async function clear(pick: NotificationsPick) {
  if ((await action.run(() => n.clear(pick))) !== undefined) selected.value = new Set()
}
async function clearAll() {
  if (await useConfirm().ask({ title: 'Remove every notification?', verb: 'Remove all', danger: true })) clear({ all: true })
}
const badge = (level: Notification['level']) => (level === 'error' ? 'danger' : level)
</script>

<template>
  <div v-if="canChange" class="d-flex flex-wrap align-items-center gap-2 mb-2">
    <template v-if="selected.size">
      <span class="small">{{ selected.size }} selected:</span>
      <button class="btn btn-sm btn-outline-primary py-0" :disabled="action.busy.value" data-test="mark-selected-read" @click="mark(picked(), true)"><i class="bi bi-check2-circle me-1" />Mark read</button>
      <button class="btn btn-sm btn-outline-secondary py-0" :disabled="action.busy.value" data-test="mark-selected-unread" @click="mark(picked(), false)"><i class="bi bi-envelope me-1" />Mark unread</button>
      <button class="btn btn-sm btn-outline-danger py-0" :disabled="action.busy.value" data-test="clear-selected" @click="clear(picked())"><i class="bi bi-trash me-1" />Remove</button>
      <button class="btn btn-sm btn-link py-0" @click="selected = new Set()">Unselect</button>
    </template>
    <span class="me-auto" />
    <input v-model="text" type="search" class="form-control form-control-sm w-auto" placeholder="Filter the text" aria-label="Filter the text" data-test="text-filter" />
    <button class="btn btn-sm btn-outline-primary" :disabled="action.busy.value || !n.unread" data-test="mark-all-read" @click="mark({ all: true }, true)">Mark all read</button>
    <button class="opens btn btn-sm btn-outline-danger" :disabled="action.busy.value || !data?.notifications.length" data-test="clear-all" @click="clearAll">Remove all</button>
  </div>
  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.notifications.length" empty-text="No notifications." />
  <table v-if="data?.notifications.length" class="table table-sm" data-test="notifications">
    <thead>
      <tr>
        <th v-if="canChange" style="width: 1px">
          <input class="form-check-input" type="checkbox" title="Select all" data-test="select-all" :checked="allSelected" :indeterminate="selected.size > 0 && !allSelected" @change="toggleAll" />
        </th>
        <SortTh :t="table" col="at">When</SortTh>
        <SortTh :t="table" col="level">Level</SortTh>
        <SortTh :t="table" col="category">About</SortTh>
        <SortTh :t="table" col="text">Text</SortTh>
        <SortTh :t="table" col="from" class="d-none d-md-table-cell">From</SortTh>
        <SortTh :t="table" col="read" class="d-none d-md-table-cell">Read</SortTh>
      </tr>
    </thead>
    <tbody>
      <tr v-for="x in pager.items.value" :key="x.id" :class="{ 'table-active': selected.has(x.id), 'fw-semibold': !x.read }" data-test="notification">
        <td v-if="canChange"><input class="form-check-input" type="checkbox" data-test="select-notification" :checked="selected.has(x.id)" @change="toggle(x)" /></td>
        <td class="small text-nowrap">{{ date(x.at) }}</td>
        <td><span class="badge" :class="`text-bg-${badge(x.level)}`">{{ x.level }}</span></td>
        <td class="small">{{ x.category }}</td>
        <td class="text-break">{{ x.text }}</td>
        <td class="d-none d-md-table-cell small">{{ fromLabel(x.audience) }}</td>
        <td class="d-none d-md-table-cell small">{{ x.read ? 'read' : 'unread' }}</td>
      </tr>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>

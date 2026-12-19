<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { useAction } from '@/composables/useAction'
import { useConfirm } from '@/stores/confirm'
import { useStatus } from '@/stores/status'

const { t } = useI18n()

// a manga menu's watch item: Watch when it isn't watched, else Stop watching (asked first)
const props = defineProps<{ provider: string; mangaId: string; watch?: number; title?: string }>()
const emit = defineEmits<{ changed: [] }>()
const st = useStatus()
const action = useAction()

function add() {
  action
    .run(
      () =>
        ok(
          client.POST('/v1/watches', {
            body: { provider: props.provider, manga_id: props.mangaId }
          })
        ),
      (w) => t('watches.toast.watching', { title: w.title })
    )
    .then((w) => w && emit('changed'))
}
async function stop() {
  const id = props.watch!
  const yes = await useConfirm().ask({
    title: t('watches.stop.title', { title: props.title ?? props.mangaId }),
    body: t('watches.stop.body'),
    verb: t('plan.verb.stop_watching'),
    danger: true
  })
  if (!yes) return
  const r = await action.run(
    () => ok(client.DELETE('/v1/watches/{id}', { params: { path: { id } } })).then(() => true),
    t('watches.toast.stopped')
  )
  if (r) emit('changed')
}
</script>

<template>
  <button
    v-if="!watch && st.allows('POST /v1/watches')"
    class="dropdown-item"
    data-test="watch"
    @click="add"
  >
    <i class="bi bi-eye me-2" />{{ t('watches.item.watch') }}
  </button>
  <button
    v-else-if="watch && st.allows('DELETE /v1/watches/{id}')"
    class="dropdown-item text-danger opens"
    data-test="unwatch"
    @click="stop"
  >
    <i class="bi bi-eye-slash me-2" />{{ t('watches.item.stop') }}
  </button>
</template>

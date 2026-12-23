import { computed, ref, shallowRef, watch } from 'vue'
import type { ChapterSource, Job, VolumeChapterRef } from '@/api/schemas'
import { errorMessage } from '@/api/errors'
import { t } from '@/i18n'
import { num } from '@/composables/format'
import { finishedStatuses, useJobs } from '@/stores/jobs'

// from: another provider than the manga's
export type DownloadChapters = (list: VolumeChapterRef[], from?: ChapterSource) => Promise<Job>

// chapters downloaded in place: start queues them, job is how it goes, over gets the ones that
// came, failed says why the others didn't
export function useChapterDownload(
  download: () => DownloadChapters | undefined,
  over?: (came: (c: VolumeChapterRef) => boolean) => void
) {
  const jobs = useJobs()
  const asked = shallowRef<{ job?: Job; list: VolumeChapterRef[] }>()
  const job = computed(() => {
    const j = asked.value?.job
    return j && (jobs.list.find((l) => l.id === j.id) ?? j)
  })
  const failed = ref<string[]>([])

  function reset() {
    asked.value = undefined
    failed.value = []
  }
  async function start(list: VolumeChapterRef[], from?: ChapterSource) {
    const mine = { list }
    asked.value = mine
    failed.value = []
    try {
      const started = await (from ? download()!(list, from) : download()!(list))
      if (asked.value?.list === list) asked.value = { list, job: started }
    } catch (e) {
      if (asked.value?.list !== list) return
      asked.value = undefined
      failed.value = [errorMessage(e)]
    }
  }
  watch(
    () => !!job.value && finishedStatuses.includes(job.value.status),
    (done) => {
      if (!done || !asked.value) return
      const { list } = asked.value
      const results = new Map((job.value!.results ?? []).map((r) => [r.chapter, r]))
      const came = (c: VolumeChapterRef) => {
        const r = results.get(c.number)
        return !!r && !r.error && !r.unavailable && !!(r.path || r.skipped)
      }
      failed.value = list
        .filter((c) => !came(c))
        .map((c) => {
          const r = results.get(c.number)
          const why = r
            ? r.error || r.unavailable || job.value!.error || t('volumes.get.stopped')
            : t('volumes.get.not_listed')
          return t('volumes.get.failed', { n: num(c.number), why })
        })
      asked.value = undefined
      over?.(came)
    }
  )
  return { busy: computed(() => !!asked.value), job, failed, start, reset }
}

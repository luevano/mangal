import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import JobProgress from '../JobProgress.vue'

describe('JobProgress', () => {
  it('splits a download by how its chapters went, the one going filled by its part', () => {
    const w = mount(JobProgress, {
      props: {
        part: 0.5,
        legend: true,
        results: [
          { chapter: 1, title: '', path: '/a.cbz', status: 'new' },
          { chapter: 2, title: '', path: '/b.cbz', status: 'exists', skipped: 'exists' },
          { chapter: 3, title: '', unavailable: 'paid' },
          { chapter: 4, title: '', error: 'boom' },
          { chapter: 5, title: '' },
          { chapter: 6, title: '' }
        ]
      }
    })
    expect(w.find('[data-test=job-legend]').text()).toBe(
      '1 downloaded1 already there1 unavailable1 failed2 to go'
    )
    const grow = (c: string) => (w.find(`.job-${c}`).element as HTMLElement).style.flexGrow
    expect(grow('going')).toBe('0.5')
    expect(grow('todo')).toBe('1.5')
    expect(w.find('[data-test=job-parts]').attributes('aria-valuenow')).toBe('67')
  })

  it('stays a plain bar without results', () => {
    const w = mount(JobProgress, { props: { done: 1, total: 4 } })
    expect(w.find('[data-test=job-parts]').exists()).toBe(false)
    expect(w.find('.progress').attributes('aria-valuenow')).toBe('25')
  })
})

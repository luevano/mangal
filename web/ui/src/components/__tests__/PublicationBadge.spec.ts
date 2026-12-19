import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PublicationBadge from '../PublicationBadge.vue'

describe('PublicationBadge', () => {
  it('shows each status with its label and color, unknown for none', () => {
    const cases: [string | undefined, string, string][] = [
      ['releasing', 'Releasing', 'text-bg-success'],
      ['finished', 'Finished', 'text-bg-primary'],
      ['hiatus', 'Hiatus', 'text-bg-warning'],
      ['cancelled', 'Cancelled', 'text-bg-danger'],
      ['not_yet_released', 'Not yet released', 'pub-upcoming'],
      [undefined, 'Unknown', 'text-bg-secondary'],
      ['UNKNOWN', 'Unknown', 'text-bg-secondary']
    ]
    for (const [status, label, cls] of cases) {
      const w = mount(PublicationBadge, { props: { status } })
      expect(w.text()).toBe(label)
      expect(w.find('[data-status]').classes()).toContain(cls)
    }
  })

  it('says where the dates and status come from', () => {
    const w = mount(PublicationBadge, {
      props: { status: 'finished', dates: 'May 2001 - October 2014', from: 'AniList' }
    })
    expect(w.find('[data-test="publication-run"]').attributes('title')).toBe(
      'Published (from AniList)'
    )
    expect(w.find('[data-status]').attributes('title')).toBe('From AniList')
    expect(
      mount(PublicationBadge, { props: { status: 'finished', dates: 2001 } })
        .find('[data-status]')
        .attributes('title')
    ).toBeUndefined()
  })
})

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { t, tCode } from '@/i18n'
import CodeText from '@/components/CodeText.vue'
import PagerNav from '@/components/PagerNav.vue'
import FormModal from '@/components/FormModal.vue'
import { applyLabel, stepLink } from '@/composables/health'
import type { HealthAction } from '@/api/schemas'

describe('wording dictionary', () => {
  it('renders messages with their placeholders', () => {
    expect(t('common.cancel')).toBe('Cancel')
    expect(t('pager.range', { from: 1, to: 50, total: 120 })).toBe('1–50 of 120')
  })

  it('renders an x_code arg as the message x, in tCode and CodeText', () => {
    const args = { from: '1', to: '2', total_code: 'common.cancel' }
    expect(tCode('pager.range', args, 'en')).toBe('1–2 of Cancel')
    expect(mount(CodeText, { props: { code: 'pager.range', args, english: 'en' } }).text()).toBe(
      '1–2 of Cancel'
    )
  })

  it('throws on a missing key in tests', () => {
    expect(() => t('no.such.key')).toThrow(/missing message no.such.key/)
  })

  it('reaches the components through t', () => {
    const pager = mount(PagerNav, { props: { total: 120, size: 50, modelValue: 0 } })
    expect(pager.text()).toBe('‹ Prev1–50 of 120Next ›')
    const form = mount(FormModal, { props: { title: 'x', open: true } })
    expect(form.find('[data-test=form-submit]').text()).toBe('OK')
    expect(form.text()).toContain('Cancel')
  })

  it('has a label for every health action kind', () => {
    const kinds = [
      'link',
      'pick',
      'unlink',
      'dismiss-pick',
      'backups',
      'sources',
      'move',
      'mark',
      'forget',
      'rename',
      'scan',
      'check-ids',
      'migrate',
      'origin',
      'look-up-ids',
      'upgrade',
      'merge',
      'trash',
      'empty-trash',
      'hold',
      'resume',
      'pause',
      'relink',
      'edit',
      'check',
      'log',
      'watch',
      'findings',
      'config-clean',
      'config-set',
      'login',
      'webhook',
      'update-providers',
      'delete'
    ]
    for (const kind of kinds) {
      for (const a of [
        { kind },
        {
          kind,
          watch: 1,
          provider: 'p',
          source: 'al',
          ids: ['1'],
          mark: 'hiatus',
          key: 'k',
          manga_id: 'm',
          gaps: true,
          network: true
        }
      ] as HealthAction[]) {
        stepLink(a)
        applyLabel({
          check: 'X',
          category: 'c',
          severity: 'info',
          subject: { kind: 'manga', name: 'n' },
          message: '',
          key: 'k',
          fix: { action: a }
        })
      }
    }
    expect(stepLink({ kind: 'move', provider: 'mango-mangadex' })?.label).toBe(
      'Change provider to mango-mangadex'
    )
  })
})

import { describe, expect, it } from 'vitest'
import { holdLabel, watchStates } from '../watchState'

describe('watchStates', () => {
  it('says a hold and a re-link reason from the dictionary', () => {
    expect(holdLabel('ended')).toBe('on hold: ended')
    expect(holdLabel('odd')).toBe('on hold: odd')
    const [s] = watchStates({
      needs_relink: true,
      relink_reason: 'x',
      relink_reason_code: 'watches.relink.not_found',
      relink_reason_args: { manga_id: 'abc', provider: 'mangadex' }
    })
    expect(s).toMatchObject({ text: 'needs a re-link', title: 'manga "abc" not found on mangadex' })
  })
})

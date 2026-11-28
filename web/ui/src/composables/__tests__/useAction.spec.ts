import { describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAction } from '../useAction'

describe('useAction', () => {
  it('tells an empty answer (a 204) from a failure', async () => {
    setActivePinia(createPinia())
    const { run } = useAction()
    expect(await run(async () => undefined, 'done')).not.toBeUndefined()
    expect(
      await run(async () => {
        throw new Error('no')
      })
    ).toBeUndefined()
  })
})

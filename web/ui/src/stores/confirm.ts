import { defineStore } from 'pinia'
import { ref } from 'vue'

export interface ConfirmSpec {
  title: string
  body?: string
  // the button: the action (Remove, Stop watching)
  verb: string
  danger?: boolean
}

// asks before an action that has no plan to show (ConfirmDialog, in the app): ask resolves
// true when it's confirmed. It outlives the menu or row that asked.
export const useConfirm = defineStore('confirm', () => {
  const spec = ref<ConfirmSpec>()
  let answer: ((ok: boolean) => void) | undefined
  function ask(s: ConfirmSpec): Promise<boolean> {
    answer?.(false)
    spec.value = s
    return new Promise((resolve) => (answer = resolve))
  }
  function done(ok: boolean) {
    spec.value = undefined
    answer?.(ok)
    answer = undefined
  }
  return { spec, ask, done }
})

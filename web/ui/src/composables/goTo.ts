import { useRouter, type RouteLocationRaw } from 'vue-router'
import { own } from './clickNotSelect'

// useGoTo is the click and enter of a block that leads to another page (GoToCard, GoToRow):
// it goes to to, unless the event came from something of its own inside the block
export function useGoTo(to: () => RouteLocationRaw | undefined) {
  const router = useRouter()
  return (e: Event) => {
    const target = to()
    if (!target) return
    const block = e.currentTarget as Element
    const inner = (e.target as Element).closest?.(own)
    if (inner && inner !== block && block.contains(inner)) return
    e.stopPropagation()
    void router.push(target)
  }
}

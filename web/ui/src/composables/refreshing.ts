import { reactive } from 'vue'

// the provider mangas "Refresh the data" is asking the site for (busy), and how many times it
// has (done): their chapter lists show it and load again, wherever the button is
const state = reactive(new Map<string, { busy: boolean; done: number }>())
const key = (m: { provider: string; manga_id: string }) => `${m.provider}/${m.manga_id}`

export const refreshState = (m?: { provider: string; manga_id: string }) =>
  (m && state.get(key(m))) || { busy: false, done: 0 }

export function setRefreshing(
  m: { provider: string; manga_id: string },
  busy: boolean,
  done = false
) {
  state.set(key(m), { busy, done: refreshState(m).done + (done ? 1 : 0) })
}

// how a manga is watched, as picked (WatchFields): '' for no watch, where that's offered
export interface WatchOptions {
  watch: '' | 'paused' | 'started'
  from: number | string
  schedule: string
  // the server's watch.gaps unless picked
  gaps?: boolean
}
export const watchOptions = (watch: WatchOptions['watch'] = 'started'): WatchOptions => ({
  watch,
  from: '',
  schedule: ''
})
// what a new watch is asked with
export const watchBody = (o: WatchOptions) => ({
  enabled: o.watch === 'started',
  from: o.from === '' ? undefined : Number(o.from),
  schedule: o.schedule.trim() || undefined,
  gaps: o.gaps
})

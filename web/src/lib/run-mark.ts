import type { components } from '~/types/api'

export type RunMarkState = 'whole' | 'gaps' | 'unread' | 'refused'

/** Which of `RunMark`'s shapes a run takes: a run that was not read is marked by why, whatever it counts. */
export function runMark(run: Pick<components['schemas']['ProjectLastRun'], 'gaps' | 'status'>): RunMarkState {
  if (run.status === 'read') {
    return run.gaps ? 'gaps' : 'whole'
  }
  return run.status === 'stored-unread' ? 'unread' : 'refused'
}

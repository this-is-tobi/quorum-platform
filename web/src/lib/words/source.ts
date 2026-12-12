import type { components } from '~/types/api'
import { commitWords, plural } from './values'

/**
 * Where a review's diff came from, as `meta.source` of a quorum result records it
 * (quorum's JSON result page, "The source"): five kinds, and the id of each commit
 * in full.
 */
export type Source
  = | { kind: 'diff' }
    | { kind: 'range', base: string, mergeBase: string, head: string, objectFormat: string }
    | { kind: 'local' | 'staged', head: string | null, objectFormat: string }
    | { kind: 'paths', commit: string, paths: string[], skips: boolean, objectFormat: string }

/**
 * The source as a sentence of the app: `range <base>...<head>`, `<n> path(s) at
 * <commit>`, `local changes at <head>` or `local changes before a first commit`, the
 * same for staged ones, and `a diff`. A kind a later release adds is a source it cannot
 * describe, never an error: the rest of the result is read all the same.
 */
export function sourceWords(source: Source | Record<string, unknown>): string {
  const known = source as Source
  switch (known.kind) {
    case 'diff':
      return 'a diff'
    case 'range':
      return `range ${commitWords(known.base)}...${commitWords(known.head)}`
    case 'local':
    case 'staged':
      return known.head === null
        ? `${known.kind} changes before a first commit`
        : `${known.kind} changes at ${commitWords(known.head)}`
    case 'paths':
      return `${plural(known.paths.length, 'path')} at ${commitWords(known.commit)}`
    default:
      return 'a source this platform cannot describe'
  }
}

type Run = components['schemas']['RunView']

const provenanceWords: Record<Run['provenance'], string> = {
  upload: 'uploaded',
  ci: 'sent by CI',
  runner: 'run by a runner',
}

/**
 * How a run reached the platform, in a few words: `uploaded by <name>`, `uploaded`, `sent by CI` and `run by a runner`. It lives
 * with the source's words, which the run's page and the runs' list both draw, so that neither page's words depend on the other's.
 */
export function provenanceOf(run: Pick<Run, 'provenance' | 'uploadedBy'>): string {
  const by = run.provenance === 'upload' && run.uploadedBy !== '' ? ` by ${run.uploadedBy}` : ''
  return `${Object.hasOwn(provenanceWords, run.provenance) ? provenanceWords[run.provenance] : run.provenance}${by}`
}

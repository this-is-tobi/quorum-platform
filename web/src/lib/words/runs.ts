import type { components } from '~/types/api'
import { provenanceShort } from './ci'
import { provenanceOf, sourceWords } from './source'
import { compactCount, count, duration } from './values'

type Row = components['schemas']['RunRow']

/** The page's title. */
export const runsTitle = 'Runs'

/** The headers of the runs' table: the last one only a screen reader reads. */
export const runsColumns = { run: 'Run', source: 'Source', quorum: 'quorum', provenance: 'Provenance', received: 'Received', kept: 'Kept', gaps: 'Gaps', took: 'Took', tokens: 'Tokens', status: 'Status' } as const

/** The name of the runs' table, and its caption, which only a screen reader reads. */
export const runsTable = (project: string) => ({ label: `Runs of ${project}`, caption: `Runs of ${project}, newest first` })

/** The words of a cell that has nothing to say, and of the gaps of a run that listed none. */
export const runsNone = { none: 'none', withheld: 'withheld', dash: '—' } as const

/** The runs' line: the project, how many runs it holds, then those stored and not read and those refused when read, when there are any. */
export function runsLine(project: string, runs: number, stored: number, refused: number): string {
  return [
    project,
    `${count(runs)} ${runs === 1 ? 'run' : 'runs'}`,
    stored > 0 ? `${count(stored)} stored, not read` : undefined,
    refused > 0 ? `${count(refused)} refused when read` : undefined,
  ].filter(part => part !== undefined).join(' · ')
}

/** The badge of a run that is not read: its words, and the icon that says it. Nothing for a run that was read. */
export function statusBadge(status: Row['status']): { label: string, icon: 'clock' | 'octagon-x', tone: 'warning' | 'critical' } | undefined {
  switch (status) {
    case 'stored-unread':
      return { label: 'stored, not read', icon: 'clock', tone: 'warning' }
    case 'refused':
      return { label: 'refused when read', icon: 'octagon-x', tone: 'critical' }
    default:
      return undefined
  }
}

/** The cells of a run's row, in words; a run nothing was read of has a dash where it has no figure. */
export interface RunCells {
  source: string
  /** Who sent the run: `uploaded by <name>`, or `CI · <what started the job>` for a run whose CI claims the row holds. */
  provenance: string
  kept: string
  gaps: { text: string, count: number }
  took: string
  tokens: string
  /** The cells that say nothing, drawn quietly. */
  quiet: { kept: boolean, gaps: boolean, took: boolean, tokens: boolean }
}

export function runCells(row: Row): RunCells {
  const read = row.status === 'read'
  const gaps = row.gaps ?? 0
  const stated = row.tokensIn !== undefined && row.tokensOut !== undefined
  const tokens = !read ? runsNone.dash : stated ? `${compactCount(row.tokensIn!)} in · ${compactCount(row.tokensOut!)} out` : row.view === 'public' ? runsNone.withheld : runsNone.dash
  return {
    source: row.source === undefined ? '' : sourceWords(row.source),
    provenance: row.provenance === 'ci' && row.claims !== undefined ? provenanceShort(row.claims) : provenanceOf(row),
    kept: read ? `${count(row.kept)} · ${count(row.new)} new` : runsNone.dash,
    gaps: { text: !read ? runsNone.dash : gaps === 0 ? runsNone.none : count(gaps), count: read ? gaps : 0 },
    took: read && row.durationMs !== undefined ? duration(row.durationMs) : runsNone.dash,
    tokens,
    quiet: { kept: !read, gaps: !read || gaps === 0, took: !read || row.durationMs === undefined, tokens: !stated },
  }
}

/** The button that reads the next page. */
export const showMoreRuns = 'Show more runs'

/** What the page says while the project has no run. */
export const noRunsYet = { title: 'No run yet.', description: 'Run quorum with -f json, then upload its result.' } as const

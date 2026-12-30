import type { components } from '~/types/api'
import { provenanceShort } from './ci'
import { lastRunState, readWhole } from './projects'
import { provenanceOf, sourceWords } from './source'
import { compactCount, count, counted, duration } from './values'

type Row = components['schemas']['RunRow']

/** The page's title. */
export const runsTitle = 'Runs'

/** The headers of the runs' table. */
export const runsColumns = { run: 'Run', read: 'What it read', quorum: 'quorum', when: 'When', took: 'Took', tokens: 'Tokens', kept: 'Kept', new: 'New', state: 'State' } as const

/** The name of the runs' table, and its caption, which only a screen reader reads. */
export const runsTable = (project: string) => ({ label: `Runs of ${project}`, caption: `Runs of ${project}, newest first` })

/** The words of a cell whose figure is missing. */
export const runsNone = { withheld: 'withheld', dash: '—' } as const

/** The heading of the two graphs under the table. */
export const coveredAndCost = 'What they covered and cost'

/** The line under the page's title: how many runs the project holds, then those not read and those refused, when there are any. */
export function runsLine(runs: number, stored: number, refused: number): string {
  return [
    counted(runs, 'run'),
    stored > 0 ? `${count(stored)} stored, not read` : undefined,
    refused > 0 ? `${count(refused)} refused when read` : undefined,
  ].filter(part => part !== undefined).join(' · ')
}

/** The cells of a run's row, in words; a run nothing was read of has a dash where it has no figure. */
export interface RunCells {
  source: string
  /** Who sent the run: `uploaded by <name>`, or `CI · <what started the job>` for a run whose CI claims the row holds. */
  sender: string
  took: string
  tokens: string
  kept: string
  new: string
  state: string
  /** The cells that say nothing, or a zero, drawn quietly. */
  quiet: { source: boolean, took: boolean, tokens: boolean, kept: boolean, new: boolean }
}

export function runCells(row: Row): RunCells {
  const read = row.status === 'read'
  const stated = row.tokensIn !== undefined && row.tokensOut !== undefined
  const tokens = !read ? runsNone.dash : stated ? `${compactCount(row.tokensIn!)} in · ${compactCount(row.tokensOut!)} out` : row.view === 'public' ? runsNone.withheld : runsNone.dash
  return {
    source: row.source === undefined ? runsNone.dash : sourceWords(row.source),
    sender: row.provenance === 'ci' && row.claims !== undefined ? provenanceShort(row.claims) : provenanceOf(row),
    took: read && row.durationMs !== undefined ? duration(row.durationMs) : runsNone.dash,
    tokens,
    kept: read ? count(row.kept) : runsNone.dash,
    new: read ? count(row.new) : runsNone.dash,
    state: lastRunState(row) ?? readWhole,
    quiet: { source: row.source === undefined, took: !read || row.durationMs === undefined, tokens: !stated, kept: !read || row.kept === 0, new: !read || row.new === 0 },
  }
}

/** The button that reads the next page. */
export const showMoreRuns = 'Show more runs'

/** What the page says while the project has no run. */
export const noRunsYet = { title: 'No run yet.', description: 'Run quorum with -f json, then upload its result.' } as const

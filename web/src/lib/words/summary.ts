import type { components } from '~/types/api'
import { commitWords, durationWords, plural, timeWords } from './values'

type Summary = components['schemas']['Summary']

/** A line of the summary: its label, and what it says. */
interface SummaryLine {
  label: string
  text: string
}

/** The summary's words: the head line and the lines under it. */
export interface SummaryWords {
  head: string
  lines: SummaryLine[]
}

function headWords(project: string, run: Summary['lastRun'], now: Date): string {
  if (run === undefined) {
    return `${project} · no run yet`
  }
  const head = run.head === undefined ? '' : ` of ${commitWords(run.head)}`
  return `${project} · last run #${run.number}${head} (${timeWords(new Date(run.receivedAt), now)}, ${run.view === 'public' ? 'a public view' : 'a full result'})`
}

/**
 * A project's summary as Decision 34 words it: `<project> · last run #<n> of <head> (<time>, <a full result |
 * a public view>)` or `<project> · no run yet`, then the lines `open`, `triage`, `proofs`, `ageing` and `trend`.
 * What the platform counted is said as counted: a day, a count and a duration are the rules of the other views.
 */
export function summaryWords(project: string, summary: Summary, now: Date): SummaryWords {
  const { open, triage, oldestOpen, trend } = summary
  const median = triage.medianDecisionMs === undefined ? [] : [`median ${durationWords(triage.medianDecisionMs)} to decide, last 7 days`]
  const ageing = oldestOpen === undefined
    ? 'no open finding'
    : `oldest open ${plural(oldestOpen.days, 'day')} (${oldestOpen.profile}, ${oldestOpen.level ?? 'unreviewed'})`
  return {
    head: headWords(project, summary.lastRun, now),
    lines: [
      { label: 'open', text: open.total === 0 ? '0' : `${open.total}: ${open.byProfile.map(p => `${p.profile} ${p.count}`).join(' · ')}` },
      { label: 'triage', text: [`${triage.undecided} undecided`, `${triage.true} true`, `${triage.false} false`, `${triage.notExploitable} not exploitable`, ...median].join(' · ') },
      { label: 'proofs', text: 'none validated: no validator runs on this platform yet' },
      { label: 'ageing', text: `${ageing} · no due dates set` },
      { label: 'trend', text: `kept per run, last 8: ${trend.keptPerRun.length === 0 ? 'none' : trend.keptPerRun.join(' ')} · new this week ${trend.newThisWeek} · resolved this week ${trend.resolvedThisWeek}` },
    ],
  }
}

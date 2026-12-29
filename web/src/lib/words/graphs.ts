import type { components } from '~/types/api'
import { compactCount, count, duration, plural } from './values'

type Interval = components['schemas']['Interval']
type Week = components['schemas']['JudgementWeek']

/** The graphs' titles, the design's section 6 (G1 by what its bars are of). */
export const graphTitles = {
  openByProject: 'Open findings by judgement, per project',
  openByProfile: 'Open findings by judgement, per profile',
  kept: 'What each run kept',
  age: 'How long they have waited',
  judgement: 'How soon a first judgement comes',
  held: 'How often the panel was right',
  coverage: 'Coverage of each run',
  usage: 'Time and tokens per run',
} as const

/** The graphs' captions: the design's, with the two that count from a finding's first run as the amendments word them. */
export const graphCaptions = {
  open: 'Open findings whose last occurrence was kept or unreviewed. Discarded findings are not counted; a public view\'s are unknown.',
  kept: 'A finding a run did not keep is not fixed: the table says whether the run read its file whole.',
  age: 'Age counts from the run that first found the finding, not from when its code was written.',
  judgement: 'From the run that first found a finding to its first judgement by a person. Batch decisions count here; their time on the page does not count in the median time to decide.',
  coverage: 'A file not reviewed whole gives no evidence that a finding left it.',
  usage: 'Tokens as quorum counted them; a public view withholds them.',
} as const

/** The held graph's caption, which says how many kept findings it leaves out because nobody judged them. */
export function heldCaption(undecided: number): string {
  const left = undecided === 1
    ? '1 kept finding is undecided and not counted, so this says nothing yet about it.'
    : `${count(undecided)} kept findings are undecided and not counted, so this says nothing yet about them.`
  return `Counts findings a person judged. ${left} Each finding's votes, lens by lens, are on its page.`
}

/** The headers of the open findings' table: the group is a project or a profile. */
export function openColumns(by: 'project' | 'profile') {
  return { group: by === 'project' ? 'Project' : 'Profile', open: 'Open', undecided: 'Undecided', true: 'True', notExploitable: 'Not exploitable', false: 'False', unreviewed: 'Unreviewed' }
}

/** The headers of the kept findings' table. */
export const keptColumns = { run: 'Run', received: 'Received', kept: 'Kept', new: 'New', seen: 'Seen before', wholeAbsent: 'Not seen, reviewed whole', noEvidence: 'Not seen, no evidence', gaps: 'Gaps' } as const

/** The headers of the age table. */
export const ageColumns = { age: 'Age', undecided: 'Undecided' } as const

/** The headers of the time to a first judgement's table. */
export const judgementColumns = { week: 'Week of', judged: 'Judged', median: 'Median', p90: '90th percentile' } as const

/** The headers of the held table. */
export const heldColumns = { group: 'Group', judged: 'Judged', held: 'Held', didNotHold: 'Did not hold', range: 'Likely range' } as const

/** The headers of the coverage table of the runs page. */
export const coverageColumns = { run: 'Run', files: 'Files', whole: 'Reviewed whole', part: 'In part', excluded: 'Excluded', unreviewed: 'Left unreviewed', gap: 'Had a gap' } as const

/** The headers of the usage table of the runs page. */
export const usageColumns = { run: 'Run', took: 'Took', tokensIn: 'Tokens in', tokensOut: 'Tokens out', cost: 'Cost' } as const

/** What a judgement is called in a legend and a tooltip, by the mark that draws it. */
export const judgementNames = { undecided: 'undecided', true: 'true', 'not-exploitable': 'not exploitable', false: 'false' } as const

/** What the filled part of the findings each run kept stands for, by how they are drawn. */
export const keptNotes = { seats: 'Filled seats are findings seen for the first time.', bars: 'The solid part is findings seen for the first time.' } as const

/** What the ages of the undecided findings are, under their title: what a seat stands for when it stands for several. */
export function ageLead(per: number): string {
  return per > 1 ? `Undecided findings. One seat stands for ${count(per)}.` : 'Undecided findings, since a run first found them.'
}

/** How the weeks of the first judgements are read, under their title. */
export const judgementLead = 'The dot is the median, the line reaches the slowest tenth.'

/** What a hollow dot of those weeks says. */
export function judgementDotNote(minimum: number): string {
  return `A hollow dot is a week with fewer than ${minimum} judged.`
}

/** How the held graph is read, under its title: the select of its groups ends the sentence. */
export const heldLead = 'The band is the likely range. Of the findings it kept that a person judged, by'

/** What the axis of the weeks says of its last one. */
export const thisWeek = 'this week'

/** The lines of the axis of a time to a first judgement. */
export const timeLines = { hour: '1 hour', day: '1 day', week: '1 week' } as const

/** The note under the column of a run that is a public view, and the cell of a run that listed no gap. */
export const keptWords = { publicView: 'public', noGaps: 'none' } as const

/** The label of the select that regroups the held graph, which only a screen reader reads. */
export const groupByLabel = 'Group by'

/** The groupings of the held graph, by the value the platform takes. */
export const heldGroupings = [
  { value: 'agreement', label: 'agreement' },
  { value: 'level', label: 'level' },
  { value: 'profile', label: 'profile' },
] as const

/** What each graph says it was reading when it did not load. */
export const graphWhat = {
  open: 'the open findings',
  kept: 'the kept findings of each run',
  age: 'the age of undecided findings',
  judgement: 'the time to a first judgement',
  held: 'the findings a person judged',
  coverage: 'the coverage of each run',
  usage: 'the time and tokens of each run',
} as const

/** What a graph of the overview says while no run has come to any project. */
export const noRunInAnyProject = 'No run yet in any project.'

/** What G3 says under its axis. */
export const noDueDates = 'no due dates set'

/** What a graph says when its aggregate holds nothing to draw: the sentence of the card's `Empty`. */
export const graphEmpty = {
  open: { title: 'This project has no open finding.' },
  kept: { title: 'No run read', description: 'No run of this project was read yet: a run stored and not read is not drawn.' },
  judgement: { title: 'No finding of this project has been judged by a person yet.' },
  held: { title: 'No kept finding judged' },
  coverage: { title: 'No run read', description: 'No run of this project was read yet: a run stored and not read is not drawn.' },
  usage: { title: 'No run read', description: 'No run of this project was read yet: a run stored and not read is not drawn.' },
} as const

/** What a graph of every project says when it holds nothing to draw: the same cases as `graphEmpty`, said of the organization's projects. */
export const graphEmptyAcross = {
  open: { title: 'No project has an open finding.' },
  judgement: { title: 'No finding has been judged by a person yet.' },
} as const

const months = new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric', timeZone: 'UTC' })

/** A day as `Nov 23`: a week's Monday, read as the UTC day the platform named, or a run's day in the browser's zone. */
export function shortDate(day: string | Date): string {
  if (typeof day === 'string') {
    return months.format(new Date(`${day}T00:00:00Z`))
  }
  return new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric' }).format(day)
}

// ── G1 ──

/** The description of the open findings: the group with the most undecided, or that none is. */
export function openDescription(label: string | undefined, undecided: number, open: number): string {
  return label === undefined || undecided === 0
    ? 'No open finding is undecided.'
    : `${label} has the most undecided findings: ${count(undecided)} of ${count(open)} open.`
}

/** A piece of a bar: its count and judgement, then the group it is of. */
export function openSegmentTip(value: number, judgement: keyof typeof judgementNames, group: string, open: number): [string, string] {
  return [`${count(value)} ${judgementNames[judgement]}`, `${group} · of ${count(open)} open`]
}

/** The words after a bar. */
export function openEnd(open: number, undecided: number): string {
  return `${count(open)} open · ${count(undecided)} undecided`
}

/** The tooltip of the words after a bar, which counts the unreviewed findings the bar leaves out. */
export function openEndTip(open: number, undecided: number, unreviewed: number): [string, string] {
  return [`${count(open)} open`, `${count(undecided)} undecided · ${unreviewed === 0 ? 'no unreviewed' : `${count(unreviewed)} unreviewed, which the panel could not vote on`}`]
}

// ── G2 ──

/** The description of the kept findings: the last run, and how many of them are new. */
export function keptDescription(run: number, kept: number, found: number): string {
  return `Run #${run} kept ${count(kept)}, ${count(found)} of them new.`
}

/** A column's tooltip: what the run kept, then which run, when, and whether it had gaps or is a public view. */
export function keptTip(kept: number, found: number, seen: number, run: number, day: string, gaps: number, isPublic: boolean): [string, string] {
  const more = [gaps > 0 ? plural(gaps, 'gap') : undefined, isPublic ? 'a public view' : undefined].filter(part => part !== undefined)
  return [`${count(kept)} kept · ${count(found)} new · ${count(seen)} seen before`, [`run #${run}`, day, ...more].join(' · ')]
}

// ── G3 ──

const ageBins: Record<string, string> = { '0-7': '0 to 7 days', '8-30': '8 to 30 days', '31-90': '31 to 90 days', '91-': 'over 90 days' }

/** An age bin in words, by the key the platform names it with. */
export function ageBinWords(key: string): string {
  return Object.hasOwn(ageBins, key) ? ageBins[key]! : key
}

/** The description of the age: the undecided findings over 90 days old, or that none is. */
export function ageDescription(over: number): string {
  return over === 0
    ? 'No undecided finding is over 90 days old.'
    : `${count(over)} undecided ${over === 1 ? 'finding is' : 'findings are'} over 90 days old.`
}

/** A column's tooltip. */
export function ageTip(undecided: number, key: string): [string, string] {
  return [`${count(undecided)} undecided`, `${ageBinWords(key)} old`]
}

// ── G4 ──

/** A week's times, as a tooltip and a table's cells say them: `1d4h`, and a dash for a week with none. */
const timeOrNone = (ms: number | undefined) => ms === undefined ? '—' : duration(ms)

/** A week's tooltip: its median and 90th percentile, then the week and how many were judged, or that none was. */
export function judgementTimeTip(week: Week, minimum: number): [string, string] {
  const day = `week of ${shortDate(week.weekStart)}`
  if (week.judged === 0) {
    return ['none judged', day]
  }
  return [`median ${timeOrNone(week.medianMs)} · 90th ${timeOrNone(week.p90Ms)}`, `${day} · ${count(week.judged)} judged${week.belowMinimum ? `, under ${minimum}` : ''}`]
}

/** A week as the cells of its table row. */
export function weekRow(week: Week, minimum: number): { week: string, judged: string, median: string, p90: string } {
  return {
    week: shortDate(week.weekStart),
    judged: `${count(week.judged)}${week.belowMinimum && week.judged > 0 ? `, under ${minimum}` : ''}`,
    median: timeOrNone(week.medianMs),
    p90: timeOrNone(week.p90Ms),
  }
}

/** The description of the time to a first judgement: the median of the last week with enough judged, or that none has. */
export function judgementDescription(medianMs: number | undefined, minimum: number): string {
  return medianMs === undefined
    ? `No week has ${minimum} first judgements yet.`
    : `The last week with ${minimum} first judgements or more took a median of ${duration(medianMs)}.`
}

// ── G5 ──

const agreements: Record<string, string> = {
  'all-kept': 'all kept',
  'one-dissent': 'one dissent',
  'two-or-more-dissent': 'two or more dissent',
  'a-vote-failed': 'a vote failed',
}

/** A group of the held graph in words: the fixed groups of the panel's agreement are worded, a level and a profile are as they are. */
export function agreementWords(key: string): string {
  return Object.hasOwn(agreements, key) ? agreements[key]! : key
}

/** The words of a row that has an interval: how many held, of how many judged. */
export function heldText(held: number, judged: number): string {
  return `${count(held)} of ${count(judged)} held`
}

/** The words of a row with too few judged to say anything of. */
export function tooFewJudged(judged: number): string {
  return `too few judged (${count(judged)})`
}

// A share times a count is a whole number of findings, to the 4 places the platform rounded the share to: a share of
// 0.29 over 100 is 28.999999999999996 in floating point and is 29 findings.
const tolerance = 1e-9

/** The likely range in findings: the low share times the judged rounded down, the high rounded up: `5 to 11 of 12`. */
export function heldRange(interval: Interval | undefined, judged: number): string {
  if (interval === undefined) {
    return tooFewJudged(judged)
  }
  return `${count(Math.floor(interval.low * judged + tolerance))} to ${count(Math.ceil(interval.high * judged - tolerance))} of ${count(judged)}`
}

/** A row's tooltip: how many held, then the group and where the share likely lies, or that too few were judged. */
export function heldTip(held: number, judged: number, group: string, interval: Interval | undefined): [string, string] {
  return [heldText(held, judged), `${group} · ${interval === undefined ? tooFewJudged(judged) : `likely ${heldRange(interval, judged)}`}`]
}

/** The description of the held graph: the group with the most judged findings. */
export function heldDescription(group: string, held: number, judged: number): string {
  return `${group}: ${heldText(held, judged)}.`
}

// ── G6, G7 ──

/** The description of the coverage: the last run's files read whole. */
export function coverageDescription(run: number, whole: number, files: number): string {
  return `Run #${run} reviewed ${count(whole)} of ${plural(files, 'file')} whole.`
}

/** The description of the usage: how long the last run took. */
export function usageDescription(run: number, durationMs: number): string {
  return `Run #${run} took ${duration(durationMs)}.`
}

/** The legend of the coverage: the three pieces of a column, in the count ramp. */
export const coverageLegend = { whole: 'reviewed whole', part: 'in part', left: 'not reviewed' } as const

/** A column's tooltip: how many of the run's files it reviewed whole, then which run, how many in part and not reviewed, and how many a gap names. */
export function coverageTip(run: number, whole: number, files: number, part: number, left: number, gapped: number): [string, string] {
  return [`${count(whole)} of ${count(files)} files reviewed whole`, `run #${run} · ${count(part)} in part · ${count(left)} not reviewed${gapped > 0 ? `, ${count(gapped)} had a gap` : ''}`]
}

/** The titles of the two charts of the usage, and the word of a run whose tokens a public view withholds. */
export const usageWords = { took: 'Took', tokens: 'Tokens', withheld: 'withheld', none: '—' } as const

/** The tooltip of a run's time: what it took, then which run and when. */
export function tookTip(durationMs: number, run: number, day: string): [string, string] {
  return [duration(durationMs), `run #${run} · ${day}`]
}

/** The tooltip of a run's tokens: how many in all, then which run and how many in and out. */
export function tokensTip(tokensIn: number, tokensOut: number, run: number): [string, string] {
  return [`${compactCount(tokensIn + tokensOut)} tokens`, `run #${run} · ${compactCount(tokensIn)} in · ${compactCount(tokensOut)} out`]
}

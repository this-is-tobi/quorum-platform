import type { components } from '~/types/api'
import { relatedBasis } from './finding'
import { causeWords, flagWords, gapWords, leftOutWords, relatedOffWords } from './quorum'
import { releaseRange } from './shell'
import { sourceWords } from './source'
import { commitWords, duration, isRecord, plural, relativeTime } from './values'

type Run = components['schemas']['RunView']
type Row = components['schemas']['RunRow']

/** What a run's words need besides the run: its project, and the releases of quorum the platform reads. */
export interface RunContext {
  project: string
  quorum: { first: string, last: string }
}

/** A line of the run view that holds a list: its label, and what it lists, `none` for an empty list. */
interface DetailLine {
  label: string
  items: string[]
}

/** A profile of the run view: its line, the line of its stages, and the line of what recovery did. */
interface ProfileWords {
  line: string
  stages?: string
  recovered?: string
}

/** The run view's lines (Decision 34), each of them text that a result or a person wrote parts of. */
export interface RunWords {
  head: string
  facts?: string
  profiles: ProfileWords[]
  details: DetailLine[]
  /** Whether the result's bytes are offered: for a run stored and not read. */
  download: boolean
}

const withheld = 'withheld from a public view'

// What a result holds, read as an object's own keys and checked for its type: a result is an
// attacker's text, and `constructor` is no profile of it.
const own = (root: Record<string, unknown> | undefined, key: string): unknown => root !== undefined && Object.hasOwn(root, key) ? root[key] : undefined
const record = (value: unknown): Record<string, unknown> | undefined => isRecord(value) ? value : undefined
const count = (value: unknown): number | undefined => typeof value === 'number' && Number.isFinite(value) ? value : undefined
const text = (value: unknown): string | undefined => typeof value === 'string' ? value : undefined
const records = (value: unknown): Record<string, unknown>[] | undefined => Array.isArray(value) ? value.filter(isRecord) : undefined

const grouped = new Intl.NumberFormat('en-US')

/** A cost in dollars with the cents at least, and a tiny cost as far as it goes: `1.50`, `0.0042`. */
function dollars(cost: number): string {
  const [whole = '0', cents = ''] = cost.toFixed(4).split('.')
  return `${whole}.${cents.replace(/0+$/, '').padEnd(2, '0')}`
}

const provenanceWords: Record<Run['provenance'], string> = {
  upload: 'uploaded',
  ci: 'sent by CI',
  runner: 'run by a runner',
}

function headOf(run: Run, context: RunContext): string {
  const parts = [`Run #${run.number}`, context.project, sourceWords(run.source ?? {}), `quorum ${run.quorumVersion}`, run.view === 'public' ? 'a public view' : 'a full result']
  const by = run.provenance === 'upload' && run.uploadedBy !== '' ? ` by ${run.uploadedBy}` : ''
  return [...parts, `${Object.hasOwn(provenanceWords, run.provenance) ? provenanceWords[run.provenance] : run.provenance}${by}`].join(' · ')
}

function plainVersion(version: string): [number, number, number] | undefined {
  const match = /^(\d+)\.(\d+)\.(\d+)$/.exec(version)
  return match ? [Number(match[1]), Number(match[2]), Number(match[3])] : undefined
}

// A release is newer than the platform's when it is a plain release past the last it reads; a
// pre-release, a build and a version between two held are releases it does not hold.
function isNewer(version: string, last: string): boolean {
  const [a, b] = [plainVersion(version), plainVersion(last)]
  if (a === undefined || b === undefined) {
    return false
  }
  return a[0] !== b[0] ? a[0] > b[0] : a[1] !== b[1] ? a[1] > b[1] : a[2] > b[2]
}

/** Why a run was stored and not read, after `quorum <version>`: its release is newer than the platform's, or one it does not hold. */
export function storedReason(newer: boolean): string {
  return newer ? 'is newer than this platform' : 'is a release this platform does not hold'
}

function storedWords(run: Run, { quorum }: RunContext): string {
  return `Run #${run.number} · stored, not read: quorum ${run.quorumVersion} ${storedReason(isNewer(run.quorumVersion, quorum.last))}, which reads ${releaseRange(quorum.first, quorum.last)}. It is read once the platform is updated.`
}

// When the review started, as the result says it, in UTC, which the words name: `started 10:04:05 UTC on 2026-11-30`.
function startedWords(startedAt: string): string | undefined {
  const at = new Date(startedAt)
  return Number.isNaN(at.getTime()) ? undefined : `started ${at.toISOString().slice(11, 19)} UTC on ${at.toISOString().slice(0, 10)}`
}

function factsOf(run: Run): string {
  return [
    run.profiles.map(profile => profile.profile).join(', '),
    run.startedAt === undefined ? undefined : startedWords(run.startedAt),
    run.durationMs === undefined ? undefined : `took ${duration(run.durationMs)}`,
    run.ingestMs === undefined ? undefined : `read in ${duration(run.ingestMs)}`,
  ].filter(part => part !== undefined && part !== '').join(' · ')
}

function profileWords(profile: Run['profiles'][number], meta: Record<string, unknown> | undefined, isPublic: boolean): ProfileWords {
  const held = record(own(record(own(meta, 'profiles')), profile.profile))
  const research = record(own(held, 'research'))
  const kept = `${profile.kept} kept, ${profile.discarded} discarded, ${profile.unreviewed} unreviewed`
  const parts = count(own(research, 'parts'))
  const listed = count(own(research, 'listed'))
  let line = `${profile.profile} · ${kept}`
  if (isPublic) {
    line = `${profile.profile}  research withheld from a public view · ${kept}`
  } else if (parts !== undefined && listed !== undefined) {
    line = `${profile.profile}  research ${plural(parts, 'part')} · ${plural(listed, 'finding')} listed · panel ${plural(profile.votes, 'vote')} · ${kept}`
  }

  const words: ProfileWords = { line }
  const stages = ['research', 'dedup', 'panel'].flatMap((stage) => {
    const took = count(own(record(own(held, 'stages')), stage))
    return took === undefined ? [] : [`${stage} ${duration(took)}`]
  })
  if (stages.length > 0) {
    words.stages = `stages: ${stages.join(' · ')}`
  }
  const recovery = record(own(held, 'recovery'))
  const [recovered, pieces, unread] = [count(own(recovery, 'parts')), count(own(recovery, 'pieces')), count(own(recovery, 'unreadHunks'))]
  if (recovered !== undefined && pieces !== undefined && unread !== undefined) {
    words.recovered = `recovered: ${plural(recovered, 'part')} split into ${plural(pieces, 'piece')}, ${plural(unread, 'hunk')} unread`
  }
  return words
}

const listOrNone = (items: string[]) => items.length > 0 ? items : ['none']

function adaptedLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const adaptations = records(own(meta, 'adaptations'))
  return adaptations && { label: 'adapted', items: listOrNone(adaptations.map(a => `${text(a.provider)}: ${text(a.setting)} from ${text(a.from)} to ${text(a.to)} (${causeWords(text(a.cause) ?? '')})`)) }
}

function lanesLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const lanes = record(own(meta, 'concurrency'))
  return lanes && {
    label: 'lanes',
    items: listOrNone(Object.entries(lanes).flatMap(([provider, lane]) => {
      const [start, lowest, highest, cuts] = ['start', 'lowest', 'highest', 'cuts'].map(key => count(own(record(lane), key)))
      return start === undefined || lowest === undefined || highest === undefined || cuts === undefined
        ? []
        : [`${provider}: from ${start}, between ${lowest} and ${highest}, ${plural(cuts, 'cut')}`]
    })),
  }
}

function tokensLine(meta: Record<string, unknown> | undefined, isPublic: boolean): DetailLine | undefined {
  if (isPublic) {
    return { label: 'tokens', items: [withheld] }
  }
  const usage = record(own(meta, 'usage'))
  const [input, output, cost] = ['inputTokens', 'outputTokens', 'costUsd'].map(key => count(own(usage, key)))
  if (input === undefined || output === undefined) {
    return undefined
  }
  return { label: 'tokens', items: [`${grouped.format(input)} in · ${grouped.format(output)} out${cost === undefined ? '' : ` · $${dollars(cost)}`}`] }
}

// What one part of a provider's calls (its research or its votes) counts.
function callCounts(part: unknown): { calls: number, failed: number, retried: number } {
  const held = record(part)
  const failures = record(own(held, 'failed'))
  return {
    calls: count(own(held, 'calls')) ?? 0,
    failed: Object.values(failures ?? {}).reduce<number>((sum, n) => sum + (count(n) ?? 0), 0),
    retried: count(own(held, 'retried')) ?? 0,
  }
}

function callsLine(meta: Record<string, unknown> | undefined, isPublic: boolean): DetailLine | undefined {
  if (isPublic) {
    return { label: 'calls', items: [withheld] }
  }
  const calls = record(own(meta, 'calls'))
  return calls && {
    label: 'calls',
    items: listOrNone(Object.entries(calls).map(([provider, held]) => {
      const [research, vote] = [callCounts(own(record(held), 'research')), callCounts(own(record(held), 'vote'))]
      return `${provider}: ${plural(research.calls + vote.calls, 'call')}, ${research.failed + vote.failed} failed, ${research.retried + vote.retried} retried`
    })),
  }
}

function gapsLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const gaps = records(own(meta, 'incomplete'))
  return gaps && {
    label: 'gaps',
    items: listOrNone(gaps.map((gap) => {
      const file = text(gap.file)
      return `${text(gap.profile)}: ${gapWords(text(gap.reason) ?? '')}${file === undefined ? '' : ` · ${file}`}`
    })),
  }
}

function leftOutLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const left = records(own(meta, 'leftOut'))
  return left && { label: 'left out', items: listOrNone(left.map(file => `${text(file.file)}: ${leftOutWords(text(file.reason) ?? '', text(file.rule))}`)) }
}

function flagsLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const flags = records(own(meta, 'flags'))
  return flags && {
    label: 'flags',
    items: listOrNone(flags.map((flag) => {
      const [profile, file, line] = [text(flag.profile), text(flag.file), count(flag.line)]
      const where = file === undefined ? '' : ` · ${file}${line === undefined ? '' : `:${line}`}`
      return `${profile === undefined ? '' : `${profile}: `}${flagWords(text(flag.code) ?? '')}${where}`
    })),
  }
}

function relatedLine(meta: Record<string, unknown> | undefined, source: Record<string, unknown> | undefined): DetailLine | undefined {
  const related = record(own(meta, 'relatedCode'))
  const [commit, findings, given] = [text(own(related, 'commit')), count(own(related, 'findings')), count(own(related, 'given'))]
  if (own(related, 'status') === 'on' && commit !== undefined && findings !== undefined && given !== undefined) {
    const basis = relatedBasis(source)
    return { label: 'related', items: [`read at ${commitWords(commit)}${basis === '' ? '' : `, ${basis}`}: ${given} of ${plural(findings, 'finding')} given some`] }
  }
  const reason = text(own(related, 'reason'))
  return own(related, 'status') === 'off' && reason !== undefined ? { label: 'related', items: [`off: ${relatedOffWords(reason)}`] } : undefined
}

/**
 * The lines of the run view (Decision 34): its head, when it ran, each profile with its stages and
 * what recovery did, then the lines of what adapted, the lanes, the tokens, the calls, the gaps,
 * what was left out, the flags and the related code. A line is `none` when its list is empty and is
 * left out when the result holds no such field, a public view's tokens and calls read `withheld`.
 * A run that was stored and not read, or refused when it was read, has its head alone.
 */
export function runWords(run: Run, context: RunContext): RunWords {
  if (run.status === 'stored-unread') {
    return { head: storedWords(run, context), profiles: [], details: [], download: true }
  }
  if (run.status === 'refused') {
    return { head: `Run #${run.number} · refused when read: ${run.refusal?.title ?? 'the platform has no reason of it'}`, profiles: [], details: [], download: false }
  }
  const { meta } = run
  const isPublic = run.view === 'public'
  return {
    head: headOf(run, context),
    facts: factsOf(run),
    profiles: run.profiles.map(profile => profileWords(profile, meta, isPublic)),
    details: [
      adaptedLine(meta),
      lanesLine(meta),
      tokensLine(meta, isPublic),
      callsLine(meta, isPublic),
      gapsLine(meta),
      leftOutLine(meta),
      flagsLine(meta),
      relatedLine(meta, run.source),
    ].filter(line => line !== undefined),
    download: false,
  }
}

const rowEnds: Partial<Record<Row['status'], string>> = {
  'stored-unread': 'stored, not read',
  refused: 'refused when read',
}

/**
 * A run as the list says it (Decision 34): `Run #<n> · <source> · quorum <version> · <time> · <k> kept`,
 * then `· stored, not read` for a run kept unread and `· refused when read` for one refused when it was read.
 * A run nothing was read of has no source to say.
 */
export function runRowWords(row: Row, now: Date): string {
  return [
    `Run #${row.number}`,
    row.source === undefined ? undefined : sourceWords(row.source),
    `quorum ${row.quorumVersion}`,
    relativeTime(row.receivedAt, now),
    `${row.kept} kept`,
    Object.hasOwn(rowEnds, row.status) ? rowEnds[row.status] : undefined,
  ].filter(part => part !== undefined).join(' · ')
}

import type { LocationQueryRaw, RouteLocationRaw, Router } from 'vue-router'
import type { components } from '~/types/api'

/** The queue a count opens: the filter line in the queue's language, the project it is of and the order. */
export type QueueFilter = components['schemas']['QueueFilter']

/**
 * The queue a count opens (W6): the project's own, or the one across projects (the `findings` route). A count
 * that no filter lists exactly has none, and so has a filter across projects in a router that has no `findings`
 * route: both are drawn as text, never as a link that leads nowhere. The platform writes each count's filter; the
 * one the app writes for a count is `proposedAcross`.
 */
export function filterLink(filter: QueueFilter | undefined, router: Router): RouteLocationRaw | undefined {
  if (filter === undefined) {
    return undefined
  }
  const query = filter.sort === undefined ? { q: filter.q } : { q: filter.q, sort: filter.sort }
  if (filter.project !== undefined) {
    return { name: 'queue', params: { project: filter.project }, query }
  }
  return router.hasRoute('findings') ? { name: 'findings', query } : undefined
}

/** What the filter bar draws of a queue's filter line: its controls, and the words it does not know. */
export interface FilterState {
  status: 'open' | 'resolved' | 'all'
  judgement: 'undecided' | 'true' | 'false' | 'not-exploitable' | 'all'
  profile: string
  level: 'all' | 'high' | 'medium' | 'low' | 'unreviewed'
  file: string
  /** The folder a finding's file sits in, exactly, `.` for the repository's root, which a count of a folder asks for. */
  folder?: string
  discarded: boolean
  run?: number
  newIn?: number
  age?: { from: number, to?: number }
  /** `proposed`: the findings a proposal holds, as a link of Needs attention asks for them. */
  identity?: 'proposed'
  /** What the line says of the suppressed findings, which the queue leaves out unless asked: only theirs, or them with the rest. The default, `none`, is no word. */
  suppression?: 'suppressed' | 'all'
  project?: string
  /** The words the bar does not know, one space between them, sent as they were written. */
  rest: string
}

/** The line the platform reads when the person said nothing: the open findings no judgement holds. */
export const defaultQ = 'status:open judgement:undecided'

const statuses = ['open', 'resolved', 'all'] as const
const judgements = ['undecided', 'true', 'false', 'not-exploitable', 'all'] as const
const levels = ['high', 'medium', 'low', 'unreviewed'] as const

// A word of the line that names a filter, as the platform reads it: a key, a colon and what follows.
const keyed = /^([A-Z][\w-]*):(.*)$/i
const runNumber = /^\d{1,9}$/
const ageShape = /^(\d{1,9})-(\d{1,9})?$/

// What parts two words of a line: Unicode's White_Space, which is what Go's unicode.IsSpace holds and so what the
// server splits on. Not \s, which has U+FEFF and lacks U+0085: a name that holds the first would be cut in two here
// and not there, and the next change of a control would rewrite the line into one that lists something else.
const space = /\p{White_Space}+/u

/** The words of a filter line, or of what is typed into one, parted where the server parts them. */
export const wordsOf = (line: string): string[] => line.split(space).filter(word => word !== '')

const oneOf = <T extends string>(values: readonly T[], value: string): value is T => (values as readonly string[]).includes(value)

function readAge(value: string): FilterState['age'] {
  const found = ageShape.exec(value)
  if (found === null) {
    return undefined
  }
  const from = Number(found[1])
  const to = found[2] === undefined ? undefined : Number(found[2])
  return to === undefined ? { from } : to >= from ? { from, to } : undefined
}

/**
 * The bar's state from a queue's filter line (the address' `q`). A word the bar does not know, or whose value it
 * cannot draw, stays in `rest` and is sent unchanged: the platform reads the line and refuses what is wrong with it,
 * and the app parses nothing it does not draw. A word said twice is the last one said.
 */
export function parseQ(q: string): FilterState {
  const state: FilterState = { status: 'open', judgement: 'undecided', profile: 'all', level: 'all', file: '', discarded: false, rest: '' }
  const rest: string[] = []
  for (const word of wordsOf(q)) {
    const found = keyed.exec(word)
    const key = found?.[1]
    const value = found?.[2] ?? ''
    if (key === 'status' && oneOf(statuses, value)) {
      state.status = value
    } else if (key === 'judgement' && oneOf(judgements, value)) {
      state.judgement = value
    } else if (key === 'profile' && value !== '') {
      state.profile = value
    } else if (key === 'level' && oneOf(levels, value)) {
      state.level = value
    } else if (key === 'list' && value === 'all') {
      state.discarded = true
    } else if (key === 'file' && value !== '') {
      state.file = value
    } else if (key === 'folder' && value !== '') {
      state.folder = value
    } else if ((key === 'run' || key === 'new') && runNumber.test(value) && Number(value) >= 1) {
      state[key === 'run' ? 'run' : 'newIn'] = Number(value)
    } else if (key === 'age' && readAge(value) !== undefined) {
      state.age = readAge(value)
    } else if (key === 'identity' && value === 'proposed') {
      state.identity = value
    } else if (key === 'suppression' && (value === 'none' || value === 'suppressed' || value === 'all')) {
      state.suppression = value === 'none' ? undefined : value
    } else if (key === 'project' && value !== '') {
      state.project = value
    } else {
      rest.push(word)
    }
  }
  state.rest = rest.join(' ')
  return state
}

/** The line the bar writes, in one order: status, judgement, profile, level, list, file, folder, run, new, age, identity, suppression, project, then `rest`. */
export function writeQ(state: FilterState): string {
  return [
    `status:${state.status}`,
    `judgement:${state.judgement}`,
    state.profile === 'all' ? '' : `profile:${state.profile}`,
    state.level === 'all' ? '' : `level:${state.level}`,
    state.discarded ? 'list:all' : '',
    state.file === '' ? '' : `file:${state.file}`,
    state.folder === undefined ? '' : `folder:${state.folder}`,
    state.run === undefined ? '' : `run:${state.run}`,
    state.newIn === undefined ? '' : `new:${state.newIn}`,
    state.age === undefined ? '' : `age:${state.age.from}-${state.age.to ?? ''}`,
    state.identity === undefined ? '' : `identity:${state.identity}`,
    state.suppression === undefined ? '' : `suppression:${state.suppression}`,
    state.project === undefined ? '' : `project:${state.project}`,
    state.rest,
  ].filter(word => word !== '').join(' ')
}

/** Whether a line filters: it says something other than the default does, whatever the order of its words. */
export function isFiltered(q: string): boolean {
  return writeQ(parseQ(q)) !== defaultQ
}

/** The orders the platform's queue takes, the first of them the app's default. */
const sorts = ['file', 'level', 'first-seen', 'last-seen'] as const
export type Sort = typeof sorts[number]

/**
 * The sort the address names; by file for none, or for one the platform does not take. The platform's own default is by
 * level, so every read of a queue says its sort.
 */
export function parseSort(value: unknown): Sort {
  return typeof value === 'string' && oneOf(sorts, value) ? value : 'file'
}

/** The address' query for a filter line and a sort: the app's default of either is left out, so that the default queue has a plain address. */
export function queueQuery(q: string, sort: Sort): LocationQueryRaw {
  return {
    ...(q === defaultQ ? {} : { q }),
    ...(sort === 'file' ? {} : { sort }),
  }
}

/**
 * The findings a possible match waits on, across projects: the one queue the app writes itself, since the proposals'
 * measure counts them with no queue, unlike the line of one project's matches.
 */
export const proposedAcross: QueueFilter = { q: writeQ({ ...parseQ(defaultQ), status: 'all', judgement: 'all', identity: 'proposed' }) }

/** The queue of one run's findings, whatever their status or judgement: the address' query that opens `run:<n> status:all judgement:all`. */
export function runQueue(run: number): LocationQueryRaw {
  return queueQuery(writeQ({ ...parseQ(defaultQ), status: 'all', judgement: 'all', run }), 'file')
}

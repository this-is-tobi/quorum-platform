<script setup lang="ts">
import type { ToastAction } from '~/composables/useToast'
import type { DecidedFirst, Draft, Replaced, TriageAction } from '~/lib/decision'
import type { Sort } from '~/lib/filters'
import type { components } from '~/types/api'
import { Ellipsis, FileCode } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BulkBar from '~/components/BulkBar.vue'
import DataTable from '~/components/DataTable.vue'
import ExportButton from '~/components/ExportButton.vue'
import FilterBar from '~/components/FilterBar.vue'
import HalfCircle from '~/components/HalfCircle.vue'
import PageHead from '~/components/PageHead.vue'
import PathText from '~/components/PathText.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { Empty } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import VotePips from '~/components/VotePips.vue'
import { useBatchDecide } from '~/composables/useBatchDecide'
import { useLoad } from '~/composables/useLoad'
import { useLoadMore } from '~/composables/useLoadMore'
import { useOnDemandDialog } from '~/composables/useOnDemandDialog'
import { useProjects } from '~/composables/useProjects'
import { useRowDecide } from '~/composables/useRowDecide'
import { useSession } from '~/composables/useSession'
import { usePageToasts } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { draftOf, headDecision, itemKey, maxBatch, refusedForGood, replacedBy, rowAfter, rowWith, withoutOffer } from '~/lib/decision'
import { defaultQ, isFiltered, parseQ, parseSort, queueQuery, wordsOf, writeQ } from '~/lib/filters'
import { focusLost } from '~/lib/focus'
import { loadReasonDialogs } from '~/lib/reason-dialogs'
import { rolesWith } from '~/lib/roles'
import { freeSeats, rowRoom } from '~/lib/seats'
import { shownText } from '~/lib/shown-text'
import { triageLooks } from '~/lib/triage'
import { findingWords, linePill, uploadResult } from '~/lib/words/dashboard'
import { claimWords, placeWords } from '~/lib/words/finding'
import { decisionWords, judgementValueWords, judgementWords } from '~/lib/words/judgement'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { undo } from '~/lib/words/projects'
import {
  batchRecorded,
  batchWords,
  chips,
  columns as columnWords,
  conflictToast,
  emptyStates,
  footer,
  gridLabel,
  levelAndProfile,
  listSuppressed,
  loadingWhat,
  orgLine,
  projectLine,
  proofsLine,
  recorded,
  recordedOn,
  rowMenu,
  selectFinding,
  showDiscarded,
  showMore,
  suppressedHidden,
  titleAcross,
  tooMany,
  underClaim,
} from '~/lib/words/queue'
import { pageNames } from '~/lib/words/shell'
import { votesWords } from '~/lib/words/votes'

/**
 * The queue (the design's 5.4): the findings of a project, or across projects, as the filter in the address keeps them, in
 * the order of its `sort`, by file when it names none: the filter writes the address, a data grid draws the rows, by file
 * each file's under its name, and a person triages one finding from its menu or several from the bulk bar, whose batch one
 * `Undo` takes back. The filter line goes to the API as written, which parses it and answers an unknown word in its own
 * words (PF22): the page parses nothing it sends. The page is one component for the project's queue and the queue across projects, and for every project: a new
 * project or scope forgets everything of the last (rows, selection, dialogs, the toast's `Undo`) and drops any answer
 * that was still on its way for it. A decided row stays where it is and says what holds now; the queue is read again
 * when the person asks.
 */
type Queue = components['schemas']['Queue']
type Row = components['schemas']['FindingRow']
type Decision = components['schemas']['Decision']
type BatchResult = components['schemas']['DecisionBatchResult']
interface Dialog { value: 'false' | 'not-exploitable', rows: Row[], single: boolean }

const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const { say, fail, partly, dismiss: dismissToast, forget: forgetToasts } = usePageToasts()

const scope = computed(() => route.meta.scope)
const slug = computed(() => scope.value === 'project' ? String(route.params.project) : undefined)
// What the address says, as the API reads it: the line goes to the API only when the address holds one that is more than
// white space, and the order always, the app's default being by file and the platform's by level.
const rawQ = computed(() => typeof route.query.q === 'string' && wordsOf(route.query.q).length > 0 ? route.query.q : undefined)
const sort = computed(() => parseSort(route.query.sort))
const state = computed(() => parseQ(rawQ.value ?? defaultQ))

const rowDecide = useRowDecide(() => slug.value)
const batchDecide = useBatchDecide(() => slug.value)
const recording = computed(() => rowDecide.recording.value || batchDecide.recording.value)

const rows = shallowRef<Row[]>([])
// What the last answer said besides its rows, and the line and the order it was read for: the address may already name
// others while the rows drawn are still these.
const meta = shallowRef<Omit<Queue, 'rows'> & { line?: string, sort: Sort }>()
const selected = ref(new Set<string>())
const profiles = shallowRef<string[]>([])
const loadingMore = useLoadMore(loadingWhat.more)
const grid = useTemplateRef<{ focusStop: () => void, focusRow: (index: number) => void }>('grid')
const filterBar = useTemplateRef<{ focusFilter: () => void }>('filterBar')
// An empty state's button was pressed: when the read it asked for has come, the focus it held is put somewhere that stays.
let settleAfterLoad = false

// Counts every change of what the page shows, so that an answer for what it has left is dropped.
let epoch = 0

const rowKey = (row: Row) => itemKey(row.project?.slug ?? slug.value ?? '', row.number)
const projectOf = (row: Row) => row.project?.slug ?? slug.value ?? ''

async function fetchQueue(cursor?: string, limit?: number): Promise<Queue> {
  const query = { q: rawQ.value, sort: sort.value, cursor, limit }
  const { data } = slug.value === undefined
    ? await api.GET('/v1/findings', { params: { query } })
    : await api.GET('/v1/projects/{project}/findings', { params: { path: { project: slug.value }, query } })
  if (data === undefined) {
    throw new Error('the platform answered the queue with nothing')
  }
  return data
}

function take(queue: Queue, kept: Row[] = []) {
  const { rows: page, ...rest } = queue
  rows.value = [...kept, ...page]
  meta.value = { ...rest, line: rawQ.value, sort: sort.value }
}

const load = useLoad(loadingWhat.queue, () => {
  // A next page asked for until the queue is read is that queue's: it waits for the cursor of the queue that is read.
  loadingMore.rereading()
  return fetchQueue()
})
// The rows follow the answer `useLoad` kept: a reading that a newer one replaced changes nothing.
watch(load.data, (queue) => {
  if (queue !== undefined) {
    take(queue)
    const held = new Set(rows.value.map(rowKey))
    selected.value = new Set([...selected.value].filter(key => held.has(key)))
    settleAfterRead()
    loadingMore.reset()
  }
})
// A queue that is refused or did not load shows no rows of the one before.
watch(load.error, (failure) => {
  if (failure !== undefined) {
    rows.value = []
    meta.value = undefined
    selected.value = new Set()
    settleAfterRead()
    loadingMore.reset()
  }
})

// The two dialogs of a reason are loaded when the first is asked for, and stay after it: most visits to the queue decide nothing
// that needs a reason, and the page's budget (40 KB gzipped) has no room for their code.
const reasonDialogs = useOnDemandDialog(loadingWhat.dialog, loadReasonDialogs, { fail, partly, dismiss: dismissToast })
const dialog = ref<Dialog>()
const dialogCount = ref<number>()
const dialogProject = ref<string>()
const refusal = ref('')
// What someone else decided first, of the finding the open dialog asks the reason of: the dialog stays and says it.
const decidedFirst = shallowRef<DecidedFirst>()
let returnFocus: (() => HTMLElement | null | undefined) | undefined

function forget() {
  reasonDialogs.cancel()
  selected.value = new Set()
  dialog.value = undefined
  refusal.value = ''
  decidedFirst.value = undefined
}

// A new project or scope forgets what the last one showed (and every answer still on its way for it); a new filter or sort
// keeps the rows until the new ones arrive. A route that is not the queue is the page going: nothing is read for it.
const scopeKey = computed(() => scope.value === undefined ? undefined : `${scope.value}:${slug.value ?? ''}`)
watch([scopeKey, rawQ, sort], ([key], [before]) => {
  if (key === undefined) {
    return
  }
  if (key !== before) {
    epoch++
    rows.value = []
    meta.value = undefined
    profiles.value = []
    settleAfterLoad = false
    forgetToasts()
  }
  forget()
  void load.reload()
})

onBeforeUnmount(() => {
  epoch++
  reasonDialogs.cancel()
})

// The profiles the `Profile` select offers: the project's, read once, else those of the rows loaded.
const profileProject = computed(() => slug.value ?? state.value.project)
async function readProfiles(project: string | undefined) {
  // The last project's are not this one's: with none named, the select offers the rows' profiles alone.
  profiles.value = []
  if (project === undefined) {
    return
  }
  try {
    const { data } = await api.GET('/v1/stats/open', { params: { query: { by: 'profile', project } } })
    if (data !== undefined && project === profileProject.value) {
      profiles.value = data.groups.map(group => group.key)
    }
  } catch {
    // The select then offers the profiles of the rows loaded, which a filter bar always can.
  }
}
watch(profileProject, project => void readProfiles(project), { immediate: true })
const profileOptions = computed(() => [...new Set([...profiles.value, ...rows.value.map(row => row.profile)])])

const filterProblem = computed(() => {
  const error = load.error.value
  return error instanceof ApiProblem && error.code.startsWith('filter.') ? error.title : ''
})
const failed = computed(() => load.error.value !== undefined && filterProblem.value === '')
const loading = computed(() => meta.value === undefined && load.error.value === undefined)

const archived = computed(() => scope.value === 'project' && projects.current.value?.archivedAt !== undefined)
// In a project, what the person may do there; across projects, what they may do on any of them, and a row or a selection asks
// again for the projects it is of.
const holds = (permission: string) => slug.value === undefined ? session.canSomewhere(permission) : session.can(permission, slug.value)
const mayUpload = computed(() => holds('runs.upload') && !archived.value)
const mayDecide = computed(() => holds('decisions.write') && !archived.value)
const decides = (row: Row) => mayDecide.value && session.can('decisions.write', projectOf(row))
// A person who may no longer decide is offered no decision over theirs, as on a finding's page.
watch(() => dialog.value !== undefined && !dialog.value.rows.every(decides), (lost) => {
  if (lost) {
    decidedFirst.value = undefined
  }
})

const heading = computed(() => {
  if (scope.value === 'org') {
    const active = projects.active.value
    return projects.list.value === null ? '' : orgLine(active.length, active.reduce((sum, project) => sum + (project.counts?.undecided.count ?? 0), 0), active.reduce((sum, project) => sum + (project.counts?.open.count ?? 0), 0))
  }
  const project = projects.current.value
  return project?.counts === undefined ? '' : projectLine(project.name, project.counts.undecided.count, project.counts.open.count)
})
const label = computed(() => shownText(gridLabel(scope.value === 'org' ? undefined : projects.current.value?.name ?? slug.value)))

const columns = computed(() => [
  { key: 'line', label: columnWords.line },
  { key: 'finding', label: columnWords.finding, rowHeader: true },
  { key: 'votes', label: columnWords.votes },
  { key: 'details', label: columnWords.details },
  ...mayDecide.value ? [{ key: 'menu', label: columnWords.triage }] : [],
])

// By file, each file's rows stand under its name, which the project's leads across projects, where the same path may be
// in two.
const fileOf = (row: Row) => ({ key: JSON.stringify([projectOf(row), row.file]), label: placeWords(row.file, undefined), lead: row.project?.name })
const groupOf = computed(() => meta.value?.sort === 'file' ? fileOf : undefined)

// What a row's line says to who cannot see its pill: the words of the map by file, with the project where only a heading
// would name it.
function lineWords(row: Row): string {
  const words = findingWords(row.number, shownText(placeWords(row.file, undefined)), row.line ?? 0, judgementValueWords({ value: row.judgement.value }))
  return row.project === undefined || groupOf.value === undefined ? words : `${shownText(row.project.name)}, ${words}`
}

// What a finding is, said once it is judged, expired or resolved: while it waits, the pill alone says so.
const stateOf = (row: Row) => row.judgement.value === 'undecided' && row.judgement.expired === undefined && row.lifecycle !== 'resolved' ? undefined : judgementWords(row.judgement, row.lifecycle)

// The half circle of an empty list: seats with no finding in them.
const noSeats = freeSeats(11, rowRoom)

const selectedRows = computed(() => rows.value.filter(row => selected.value.has(rowKey(row))))
const decidableRows = computed(() => selectedRows.value.filter(decides))
const everyShownSelected = computed(() => rows.value.length > 0 && selectedRows.value.length === rows.value.length)

// While the queue is read again the ask is held: the cursor is taken when the page is read, so that it is the one of the list
// then shown. An ask made of a project the page has since left reads nothing.
async function more(then?: (page: Queue) => void) {
  if (meta.value?.next === undefined) {
    return
  }
  const mine = epoch
  await loadingMore.run(async () => {
    const after = meta.value?.next
    return mine !== epoch || after === undefined ? undefined : fetchQueue(after, then === undefined ? undefined : maxBatch)
  }, (page) => {
    if (mine !== epoch) {
      return
    }
    if (page === undefined) {
      // The list that was read has nothing more: the button that asked may have left with the one before.
      void settleFocus()
      return
    }
    const firstAdded = rows.value.length
    take(page, rows.value)
    if (then === undefined) {
      void focusAdded(firstAdded)
    } else {
      then(page)
    }
  })
}

// The button that asked for the page leaves with the last one: the focus goes to the first row it added.
async function focusAdded(index: number) {
  const mine = epoch
  await nextTick()
  if (mine === epoch && focusLost()) {
    grid.value?.focusRow(index)
  }
}

// Up to 100 findings match: the rest is read in one request, so that each row carries its own decision and run.
// The bulk bar keeps the focus when its button leaves, so that this is the page's only part in it.
async function selectAllMatching() {
  await more(() => {
    selected.value = new Set(rows.value.map(rowKey))
  })
}

// A row or a button the focus was on has gone: the grid takes it, else the filter, so that it is never left on the page's body.
// A toast's Undo is one that goes: it is pressed, answers, and its toast is replaced.
async function settleFocus() {
  await nextTick()
  if (focusLost()) {
    if (grid.value === null) {
      filterBar.value?.focusFilter()
    } else {
      grid.value.focusStop()
    }
  }
}

function settleAfterRead() {
  if (settleAfterLoad) {
    settleAfterLoad = false
    void settleFocus()
  }
}

function clearSelection() {
  selected.value = new Set()
  void settleFocus()
}

function patch(next: Map<string, Row>) {
  rows.value = rows.value.map(row => next.get(rowKey(row)) ?? row)
}

// Each outcome of a batch that holds a decision of the batch's axis (the one recorded, or the one that won) is what its row says now.
function applyBatch(targets: Row[], result: BatchResult) {
  const byKey = new Map(targets.map(row => [rowKey(row), row]))
  const next = new Map<string, Row>()
  for (const outcome of result.outcomes) {
    const held = rows.value.find(row => rowKey(row) === itemKey(outcome.project, outcome.finding)) ?? byKey.get(itemKey(outcome.project, outcome.finding))
    const decision = outcome.outcome === 'recorded' ? outcome.decision : outcome.outcome === 'conflict' ? outcome.current : undefined
    if (held !== undefined && decision !== undefined) {
      next.set(rowKey(held), rowWith(held, decision))
    }
  }
  patch(next)
}

// A decision of one finding is refused to the role on its project; a batch across projects, to the one in the organization.
function refusalWords(error: unknown, project = slug.value): string {
  const denied = { role: session.role(project), action: 'decide', can: rolesWith('decisions.write') }
  return shownText(error instanceof ApiProblem ? problemTitle(error, denied) : failureWords('The decision did not reach the platform', error))
}

// Someone decided the finding first: the row says what holds now, as its page reads it (0.1.0), which is answered back.
async function rereadFinding(row: Row, mine: number) {
  try {
    const { data } = await api.GET('/v1/projects/{project}/findings/{finding}', { params: { path: { project: projectOf(row), finding: row.number }, query: { sort: sort.value } } })
    if (data === undefined) {
      throw new Error('the platform answered the finding with nothing')
    }
    if (mine === epoch) {
      patch(new Map([[rowKey(row), rowAfter(rows.value.find(held => rowKey(held) === rowKey(row)) ?? row, data)]]))
    }
    return data
  } catch {
    // The row cannot say what holds now: the queue is read again, which shows it.
    if (mine === epoch) {
      await load.reload()
    }
  }
}

// Someone decided the finding first while the dialog that asks its reason was open: it stays with what was typed, says theirs and
// follows it from then on, and the row says theirs too, for a Cancel. The run sent stays the one the dialog was opened on.
function showTheirs(row: Row, theirs: Decision) {
  patch(new Map([[rowKey(row), rowWith(rows.value.find(held => rowKey(held) === rowKey(row)) ?? row, theirs)]]))
  dialog.value = { ...dialog.value!, rows: [rowWith(row, theirs)] }
  decidedFirst.value = { theirs, pressed: true }
}

// A conflict that names no decision reads the finding, which does.
async function keepDialog(row: Row, theirs: Decision | undefined, mine: number) {
  if (theirs !== undefined) {
    showTheirs(row, theirs)
    return
  }
  const unnamed = { pressed: true }
  decidedFirst.value = unnamed
  const read = await rereadFinding(row, mine)
  const held = read && headDecision(read.decisions, 'judgement')
  // The dialog may have gone, or been asked again, while the finding was read.
  if (mine === epoch && dialog.value && decidedFirst.value === unnamed && held && held.id !== row.judgementDecision) {
    showTheirs(row, held)
  }
}

// A batch the platform failed may have recorded some of its findings before it did (a failure part-way leaves the ones before it
// recorded), and a batch's Undo refused at a later group has taken back the groups before it: the queue is read again, as a new
// filter reads it (its first page, nothing selected), and the counts with it, so that the page says what was recorded.
function readAgain() {
  selected.value = new Set()
  void projects.refresh()
  void load.reload()
}

async function undoRow(row: Row, made: Decision, replaced: Replaced | undefined, project: string, mine: number) {
  try {
    const back = await rowDecide.undo(row, made, replaced, project)
    void projects.refresh()
    if (mine !== epoch) {
      return
    }
    const held = rows.value.find(candidate => rowKey(candidate) === rowKey(row))
    if (held !== undefined) {
      patch(new Map([[rowKey(row), rowWith(held, back)]]))
    }
    say(recorded(decisionWords(back)))
  } catch (error) {
    if (mine !== epoch) {
      return
    }
    if (error instanceof ApiProblem && error.code === 'decision.conflict') {
      fail(conflictToast)
      await rereadFinding(row, mine)
    } else {
      fail(refusalWords(error, project))
    }
  }
  void settleFocus()
}

// A batch's sentence takes its mark from its counts: the check when every finding was recorded, none when only some were, and the
// failure's colour when none was.
function sayBatch(results: BatchResult[], recordedWords: (words: string, total: number) => string, action?: ToastAction) {
  const show = { all: say, some: partly, none: fail }[batchRecorded(results)]
  show(batchWords(results, recordedWords), action)
}

async function undoBatch(targets: Row[], result: BatchResult, replaced: Map<string, Replaced | undefined>, mine: number) {
  try {
    const answers = await batchDecide.undo(result, replaced)
    void projects.refresh()
    if (mine !== epoch) {
      return
    }
    for (const answer of answers) {
      applyBatch(targets, answer)
    }
    sayBatch(answers, words => recorded(words))
  } catch (error) {
    if (mine === epoch) {
      fail(refusalWords(error))
      readAgain()
    }
  }
  void settleFocus()
}

// One finding from its row's menu: its decision is a single one, whose conflict is the finding's.
async function recordOne(row: Row, draft: Draft, mine: number): Promise<boolean> {
  const replaced = replacedBy(row, draft.axis)
  // The project is fixed with the decision: an Undo of it names this one, whatever the address says by then.
  const project = projectOf(row)
  // The dialog the decision was asked in, none for an act of the menu.
  const asked = dialog.value
  try {
    const made = await rowDecide.decide(row, draft)
    void projects.refresh()
    if (mine !== epoch) {
      return true
    }
    patch(new Map([[rowKey(row), rowWith(row, made)]]))
    say(recorded(decisionWords(made)), { label: undo, run: () => void undoRow(row, made, replaced, project, mine) })
    return true
  } catch (error) {
    if (mine !== epoch) {
      return false
    }
    if (error instanceof ApiProblem && error.code === 'decision.conflict') {
      if (asked && dialog.value === asked) {
        await keepDialog(row, error.current, mine)
        return false
      }
      fail(conflictToast)
      await rereadFinding(row, mine)
      return true
    }
    if (error instanceof ApiProblem && refusedForGood(error.code)) {
      decidedFirst.value = withoutOffer(decidedFirst.value, true)
    }
    report(error, project)
    return false
  }
}

async function recordMany(targets: Row[], draft: Draft, mine: number): Promise<boolean> {
  const replaced = new Map(targets.map(row => [rowKey(row), replacedBy(row, draft.axis)]))
  try {
    const result = await batchDecide.decide(targets, draft)
    void projects.refresh()
    if (mine !== epoch) {
      return true
    }
    applyBatch(targets, result)
    selected.value = new Set()
    const any = result.outcomes.some(outcome => outcome.outcome === 'recorded')
    sayBatch([result], recordedOn, any ? { label: undo, run: () => void undoBatch(targets, result, replaced, mine) } : undefined)
    return true
  } catch (error) {
    if (mine === epoch) {
      report(error)
      readAgain()
    }
    return false
  }
}

// A refusal is said under the field of the dialog that is open, else as a toast.
function report(error: unknown, project?: string) {
  const words = refusalWords(error, project)
  if (dialog.value === undefined) {
    fail(words)
  } else {
    refusal.value = words
  }
}

async function record(targets: Row[], draft: Draft, single: boolean): Promise<boolean> {
  if (targets.length > maxBatch) {
    fail(tooMany)
    return false
  }
  refusal.value = ''
  const mine = epoch
  const asked = dialog.value
  const done = single ? await recordOne(targets[0]!, draft, mine) : await recordMany(targets, draft, mine)
  // A dialog asked since is another's.
  if (done && mine === epoch && dialog.value === asked) {
    dialog.value = undefined
  }
  void settleFocus()
  return done
}

const rowTrigger = (row: Row) => [...document.querySelectorAll<HTMLElement>('tr[data-key]')].find(candidate => candidate.dataset.key === rowKey(row))?.querySelector<HTMLElement>('[data-slot="dropdown-menu-trigger"]')

// The dialogs are drawn closed first and then opened, so that a first ask opens one as every later ask does, and takes the focus.
// While they load, the words are a toast after 300 ms; when they did not load, the toast says so and offers to load them again, and
// the focus is where the ask began (the row's menu button, or the bar's), as it is when a dialog is closed.
function ask(asked: Dialog, count: number | undefined, back: typeof returnFocus) {
  return reasonDialogs.ask(() => {
    returnFocus = back
    refusal.value = ''
    decidedFirst.value = undefined
    dialogCount.value = count
    dialogProject.value = asked.single ? projectOf(asked.rows[0]!) : undefined
    dialog.value = asked
  }, () => focusBack(back))
}

function start(action: TriageAction, targets: Row[], single: boolean) {
  // A second decision follows what the first has not yet changed: it waits for the platform's answer.
  if (!mayDecide.value || targets.length === 0 || recording.value) {
    return
  }
  const draft = draftOf(action)
  if (draft !== undefined) {
    void record(targets, draft, single)
    return
  }
  const opener = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
  void ask({ value: action as Dialog['value'], rows: targets, single }, single ? undefined : targets.length, single ? () => rowTrigger(targets[0]!) : () => opener)
}

// The dialog was opened from a menu that has closed, or from a bar that a decision may have taken away: the focus goes back
// to what opened it while that is there, else to the grid.
function focusBack(back: typeof returnFocus) {
  const target = back?.()
  if (target?.isConnected) {
    target.focus()
  } else {
    grid.value?.focusStop()
  }
}

function focusAfterDialog(event: Event) {
  event.preventDefault()
  focusBack(returnFocus)
}

const falseOpen = computed({
  get: () => dialog.value?.value === 'false',
  set: (open) => {
    if (!open) {
      dialog.value = undefined
    }
  },
})
const notExploitableOpen = computed({
  get: () => dialog.value?.value === 'not-exploitable',
  set: (open) => {
    if (!open) {
      dialog.value = undefined
    }
  },
})

function recordFromDialog(draft: Draft) {
  const asked = dialog.value
  if (asked !== undefined) {
    void record(asked.rows, draft, asked.single)
  }
}

const filtered = computed(() => rawQ.value !== undefined && isFiltered(rawQ.value))
const noResult = computed(() => meta.value !== undefined && (scope.value === 'org' ? meta.value.readRuns === 0 : meta.value.lastRun === undefined))
const noKept = computed(() => meta.value !== undefined && !filtered.value && (meta.value.total === 0 || meta.value.total === meta.value.discardedHidden))

function clearFilters() {
  settleAfterLoad = true
  void router.push({ path: route.path, query: queueQuery(defaultQ, sort.value) })
}

function showDiscardedFindings() {
  settleAfterLoad = true
  void router.push({ path: route.path, query: queueQuery(`${defaultQ} list:all`, sort.value) })
}

// The suppressed findings the line leaves out are listed with the rest of the person's filter kept.
function listTheSuppressed() {
  settleAfterLoad = true
  void router.push({ path: route.path, query: queueQuery(writeQ({ ...state.value, suppression: 'suppressed' }), sort.value) })
}

const uploadTo = computed(() => slug.value === undefined ? { name: 'upload-chooser' } : { name: 'upload', params: { project: slug.value } })
// The finding page walks one project's list: across projects the link carries the person's filter less its `project` words (a finding's neighbours are its own project's) and the sort.
const walkQuery = computed(() => scope.value === 'project' ? route.query : queueQuery(writeQ({ ...state.value, project: undefined }), sort.value))
const findingTo = (row: Row) => ({ name: 'finding', params: { project: projectOf(row), finding: row.number }, query: walkQuery.value })
</script>

<template>
  <section class="flex flex-col gap-5">
    <PageHead :title="scope === 'org' ? titleAcross : pageNames.findings">
      <!-- The line has its room before the list of projects it counts from is read, so that the rows stay where they are. -->
      <template #lead>
        <p class="min-h-6 text-sm">
          <ShownText v-if="heading" :text="heading" />
        </p>
      </template>
      <template #actions>
        <!-- What leaves the platform is a project's, an archived one's too: across projects there is no one file. -->
        <ExportButton v-if="slug !== undefined && holds('findings.export')" :project="slug" :name="projects.current.value?.name ?? slug" />
        <Button v-if="mayUpload" as-child variant="outline">
          <RouterLink :to="uploadTo">
            {{ uploadResult }}
          </RouterLink>
        </Button>
      </template>
    </PageHead>

    <!-- Inside a project the bar's switcher says it. -->
    <ProjectsFailed v-if="scope === 'org' && projects.failure.value !== null" :title="projects.failure.value" />

    <section aria-label="The queue" class="flex flex-col gap-5">
      <FilterBar
        ref="filterBar"
        :scope="scope ?? 'project'"
        :profiles="profileOptions"
        :projects="projects.active.value"
        :shown="meta?.shown"
        :total="meta?.total"
        :selected-count="meta && meta.line === rawQ ? meta.shown : undefined"
        :problem="filterProblem"
      />

      <div v-if="failed || loading || meta" class="qp-sheet text-card-foreground overflow-clip">
        <div v-if="failed" class="px-7 py-[1.375rem]">
          <ProblemNotice bare :message="load.words.value" @reload="load.reload()" />
        </div>
        <div v-else-if="loading" class="p-5">
          <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
          <p role="status" class="min-h-5 text-sm text-muted-foreground">
            <ShownText v-if="load.slow.value" :text="load.words.value" />
          </p>
          <Skeleton v-if="load.slow.value" class="mt-3 h-40 w-full" />
        </div>
        <template v-else-if="meta">
          <Empty v-if="rows.length === 0" class="border-0">
            <HalfCircle :seating="noSeats" aria-hidden="true" class="w-[9.375rem]" />
            <h2 class="qp-heading">
              {{ noResult ? emptyStates.noResult : noKept ? emptyStates.noKept(meta.readRuns, meta.discardedHidden) : emptyStates.noMatch }}
            </h2>
            <template v-if="noResult">
              <Button v-if="mayUpload" as-child variant="outline">
                <RouterLink :to="uploadTo">
                  {{ uploadResult }}
                </RouterLink>
              </Button>
            </template>
            <template v-else-if="noKept">
              <Button v-if="meta.discardedHidden > 0" type="button" variant="outline" @click="showDiscardedFindings">
                {{ showDiscarded }}
              </Button>
            </template>
            <Button v-else-if="filtered" type="button" variant="outline" @click="clearFilters">
              {{ chips.clear }}
            </Button>
          </Empty>

          <DataTable
            v-else
            ref="grid"
            :columns="columns"
            :rows="rows"
            :row-key="rowKey"
            :group-of="groupOf"
            :total="meta.shown"
            :selectable="mayDecide"
            :selected="selected"
            :label="label"
            :select-label="row => selectFinding(row.number)"
            @select="selected = $event"
            @load-more="more()"
          >
            <template #cell="{ row, column }">
              <span v-if="column.key === 'line'" class="qp-pill" :class="`qp-pill-${row.judgement.value}`">
                <span aria-hidden="true">{{ linePill(row.line ?? 0, row.number) }}</span>
                <span class="sr-only">{{ lineWords(row) }}</span>
              </span>
              <template v-else-if="column.key === 'finding'">
                <RouterLink :to="findingTo(row)" class="text-foreground text-base leading-[1.4] font-semibold wrap-anywhere after:absolute after:inset-0 hover:underline">
                  <ShownText :text="claimWords(row)" />
                </RouterLink>
                <p v-if="!groupOf" data-place class="text-muted-foreground mt-0.5 font-mono text-[0.84375rem] wrap-anywhere">
                  <template v-if="row.project">
                    <b class="text-foreground mr-1.5 font-sans font-semibold"><ShownText :text="row.project.name" /></b>{{ ' ' }}
                  </template>
                  <PathText :text="placeWords(row.file, undefined)" />
                </p>
                <p data-under class="text-muted-foreground text-sm leading-[1.4] wrap-anywhere">
                  <ShownText :text="underClaim(row, stateOf(row))" />
                </p>
              </template>
              <VotePips v-else-if="column.key === 'votes'" :votes="row.votes" />
              <template v-else-if="column.key === 'details'">
                <ShownText :text="votesWords(row.votes)" class="font-semibold" />
                <ShownText :text="levelAndProfile(row)" class="text-muted-foreground" />
              </template>
              <DropdownMenu v-else-if="column.key === 'menu' && decides(row)" :modal="false">
                <DropdownMenuTrigger as-child>
                  <Button type="button" variant="ghost" size="icon-sm" :aria-label="rowMenu.label(row.number)">
                    <Ellipsis aria-hidden="true" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem v-for="action in (['true', 'false', 'not-exploitable', 'undecided'] as const)" :key="action" :disabled="recording" @select="start(action, [row], true)">
                    <component :is="triageLooks[action].icon" aria-hidden="true" />
                    {{ triageLooks[action].label }}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem :disabled="recording" @select="start(row.lifecycle === 'resolved' ? 'reopen' : 'resolve', [row], true)">
                    <component :is="triageLooks[row.lifecycle === 'resolved' ? 'reopen' : 'resolve'].icon" aria-hidden="true" />
                    {{ triageLooks[row.lifecycle === 'resolved' ? 'reopen' : 'resolve'].label }}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem as-child>
                    <RouterLink :to="findingTo(row)" class="text-foreground hover:no-underline">
                      <FileCode aria-hidden="true" />
                      {{ rowMenu.open(row.number) }}
                    </RouterLink>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </template>
          </DataTable>
        </template>
      </div>

      <div v-if="meta" class="text-muted-foreground flex flex-col items-start gap-1 text-sm">
        <p><ShownText :text="footer(meta.discardedHidden, meta.lastRun)" /></p>
        <p v-if="meta.hidden.suppressed > 0" class="flex flex-wrap items-center gap-x-2">
          {{ suppressedHidden(meta.hidden.suppressed) }}
          <Button type="button" variant="link" size="sm" class="h-6 px-1" @click="listTheSuppressed">
            {{ listSuppressed }}
          </Button>
        </p>
        <p>{{ proofsLine }}</p>
        <Button v-if="meta.next" type="button" variant="outline" size="sm" class="mt-2 self-center" :busy="loadingMore.pending.value" @click="more()">
          {{ showMore }}
        </Button>
        <p v-if="loadingMore.words.value" role="status" class="self-center">
          <ShownText :text="loadingMore.words.value" />
        </p>
      </div>
    </section>

    <BulkBar
      v-if="mayDecide && meta"
      :count="selected.size"
      :deciding="decidableRows.length"
      :all-resolved="decidableRows.length > 0 && decidableRows.every(row => row.lifecycle === 'resolved')"
      :every-shown-selected="everyShownSelected"
      :loaded="rows.length"
      :matching="meta.shown"
      :busy="recording"
      :reading="load.pending.value"
      @act="start($event, decidableRows, false)"
      @clear="clearSelection"
      @select-all="selectAllMatching"
    />

    <template v-if="reasonDialogs.loaded.value">
      <component :is="reasonDialogs.loaded.value.whyFalse" v-model:open="falseOpen" :project="dialogProject" :count="dialogCount" :busy="recording" :refusal="refusal" :decided-first="decidedFirst" @record="recordFromDialog" @close-auto-focus="focusAfterDialog" />
      <component :is="reasonDialogs.loaded.value.whyNotExploitable" v-model:open="notExploitableOpen" :project="dialogProject" :count="dialogCount" :busy="recording" :refusal="refusal" :decided-first="decidedFirst" @record="recordFromDialog" @close-auto-focus="focusAfterDialog" />
    </template>
  </section>
</template>

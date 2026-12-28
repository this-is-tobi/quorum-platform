<script setup lang="ts">
import type { ToastAction } from '~/composables/useToast'
import type { Draft, Replaced, TriageAction } from '~/lib/decision'
import type { Sort } from '~/lib/filters'
import type { components } from '~/types/api'
import { Ellipsis, FileCode, ListFilter, Upload } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BulkBar from '~/components/BulkBar.vue'
import DataTable from '~/components/DataTable.vue'
import ExportButton from '~/components/ExportButton.vue'
import FilterBar from '~/components/FilterBar.vue'
import JudgementBadge from '~/components/JudgementBadge.vue'
import LevelBadge from '~/components/LevelBadge.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip'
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
import { draftOf, itemKey, maxBatch, replacedBy, rowAfter, rowWith } from '~/lib/decision'
import { defaultQ, isFiltered, parseQ, parseSort, queueQuery, writeQ } from '~/lib/filters'
import { focusLost } from '~/lib/focus'
import { loadReasonDialogs } from '~/lib/reason-dialogs'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { triageLooks } from '~/lib/triage'
import { uploadResult } from '~/lib/words/dashboard'
import { claimWords } from '~/lib/words/finding'
import { decisionWords } from '~/lib/words/judgement'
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
  listSuppressed,
  loadingWhat,
  orgLine,
  place,
  projectLine,
  proofsLine,
  recorded,
  recordedOn,
  rowMenu,
  seenCell,
  selectFinding,
  showDiscarded,
  showMore,
  suppressedHidden,
  tooMany,
} from '~/lib/words/queue'
import { pageNames } from '~/lib/words/shell'

/**
 * The queue (the design's 5.4): the findings of a project, or across projects, as the filter in the address keeps them, in
 * the order of its `sort`: the filter bar writes the address, a data grid draws the rows, and a person triages one
 * finding from its menu or several from the bulk bar, whose batch one `Undo` takes back. The filter line goes to the
 * API as written, which parses it and answers an unknown word in its own words (PF22): the page parses nothing it
 * sends. The page is one component for the project's queue and the queue across projects, and for every project: a new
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
// What the address says, as the API reads it: the line and the sort go to the API only when the address holds them.
const rawQ = computed(() => typeof route.query.q === 'string' && route.query.q.trim() !== '' ? route.query.q : undefined)
const rawSort = computed(() => typeof route.query.sort === 'string' ? route.query.sort : undefined)
const sort = computed(() => parseSort(route.query.sort))
const state = computed(() => parseQ(rawQ.value ?? defaultQ))

const rowDecide = useRowDecide(() => slug.value)
const batchDecide = useBatchDecide(() => slug.value)
const recording = computed(() => rowDecide.recording.value || batchDecide.recording.value)

const rows = shallowRef<Row[]>([])
const meta = shallowRef<Omit<Queue, 'rows'>>()
const selected = ref(new Set<string>())
const profiles = shallowRef<string[]>([])
const loadingMore = useLoadMore(loadingWhat.more)
const grid = useTemplateRef<{ focusStop: () => void, focusRow: (index: number) => void }>('grid')
const filterBar = useTemplateRef<{ focusLine: () => void }>('filterBar')
// An empty state's button was pressed: when the read it asked for has come, the focus it held is put somewhere that stays.
let settleAfterLoad = false

// Counts every change of what the page shows, so that an answer for what it has left is dropped.
let epoch = 0

const rowKey = (row: Row) => itemKey(row.project?.slug ?? slug.value ?? '', row.number)
const projectOf = (row: Row) => row.project?.slug ?? slug.value ?? ''

async function fetchQueue(cursor?: string, limit?: number): Promise<Queue> {
  const query = { q: rawQ.value, sort: rawSort.value === undefined ? undefined : sort.value, cursor, limit }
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
  meta.value = rest
}

const load = useLoad(loadingWhat.queue, () => {
  // A next page asked for before the queue was read again is not this queue's.
  loadingMore.reset()
  return fetchQueue()
})
// The rows follow the answer `useLoad` kept: a reading that a newer one replaced changes nothing.
watch(load.data, (queue) => {
  if (queue !== undefined) {
    take(queue)
    const held = new Set(rows.value.map(rowKey))
    selected.value = new Set([...selected.value].filter(key => held.has(key)))
    settleAfterRead()
  }
})
// A queue that is refused or did not load shows no rows of the one before.
watch(load.error, (failure) => {
  if (failure !== undefined) {
    rows.value = []
    meta.value = undefined
    selected.value = new Set()
    settleAfterRead()
  }
})

// The two dialogs of a reason are loaded when the first is asked for, and stay after it: most visits to the queue decide nothing
// that needs a reason, and the page's budget (40 KB gzipped) has no room for their code.
const reasonDialogs = useOnDemandDialog(loadingWhat.dialog, loadReasonDialogs, { fail, partly, dismiss: dismissToast })
const dialog = ref<Dialog>()
const dialogCount = ref<number>()
const dialogProject = ref<string>()
const refusal = ref('')
let returnFocus: (() => HTMLElement | null | undefined) | undefined

function forget() {
  reasonDialogs.cancel()
  selected.value = new Set()
  dialog.value = undefined
  refusal.value = ''
  loadingMore.reset()
}

// A new project or scope forgets what the last one showed (and every answer still on its way for it); a new filter or sort
// keeps the rows until the new ones arrive. A route that is not the queue is the page going: nothing is read for it.
const scopeKey = computed(() => scope.value === undefined ? undefined : `${scope.value}:${slug.value ?? ''}`)
watch([scopeKey, rawQ, rawSort], ([key], [before]) => {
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

const heading = computed(() => {
  if (scope.value === 'org') {
    const active = projects.active.value
    return projects.list.value === null ? '' : orgLine(active.length, active.reduce((sum, project) => sum + (project.counts?.undecided.count ?? 0), 0), active.reduce((sum, project) => sum + (project.counts?.open.count ?? 0), 0))
  }
  const project = projects.current.value
  return project?.counts === undefined ? '' : projectLine(project.name, project.counts.undecided.count, project.counts.open.count)
})
const label = computed(() => shownText(gridLabel(scope.value === 'org' ? undefined : projects.current.value?.name ?? slug.value)))

// The columns balance as the mockup's do: the claim and its path take what is left and are cut with an ellipsis (whole in the
// DOM), the votes stay on one line, and what can wait leaves as the screen narrows: `Seen` under 1,280 px in a project's queue and
// under 1,536 across projects. Across projects, `Profile` and the votes' pips leave under 1,280 px as well: at 1,024 px that grid
// is 791 px wide with the claim at its 112-px minimum, in a card of 702. A project's queue keeps its `Profile` and fits. Under
// 1,280 px the cells' padding is a little closer. Stacked, a row shows its profile and drops `Seen`.
const columns = computed(() => [
  ...scope.value === 'org' ? [{ key: 'project', label: columnWords.project, class: 'whitespace-nowrap max-xl:px-1.5' }] : [],
  { key: 'level', label: columnWords.level, sortable: true, class: 'w-24 max-xl:px-1.5' },
  { key: 'finding', label: columnWords.finding, rowHeader: true, class: 'w-full max-w-0 min-w-36 max-xl:min-w-28 max-xl:px-1.5' },
  { key: 'profile', label: columnWords.profile, class: scope.value === 'org' ? 'whitespace-nowrap max-xl:px-1.5 sm:max-xl:hidden' : 'whitespace-nowrap max-xl:px-1.5' },
  { key: 'votes', label: columnWords.votes, class: 'max-w-64 whitespace-nowrap max-xl:max-w-52 max-xl:px-1.5' },
  { key: 'triage', label: columnWords.triage, class: 'whitespace-nowrap max-xl:px-1.5' },
  { key: 'seen', label: columnWords.seen, sortable: true, class: scope.value === 'org' ? 'whitespace-nowrap max-2xl:hidden' : 'whitespace-nowrap max-xl:hidden' },
  ...mayDecide.value ? [{ key: 'menu', label: columnWords.triage, srOnly: true, class: 'w-12 pr-3 text-right' }] : [],
])

// The header that sorts says which way: `Seen` newest first by default, oldest first when pressed again.
const sorted = computed(() => {
  switch (sort.value) {
    case 'level': return { column: 'level', direction: 'ascending' as const }
    case 'last-seen': return { column: 'seen', direction: 'descending' as const }
    case 'first-seen': return { column: 'seen', direction: 'ascending' as const }
    default: return undefined
  }
})

function goTo(order: Sort) {
  void router.push({ path: route.path, query: queueQuery(rawQ.value ?? defaultQ, order) })
}

function sortBy(column: string) {
  if (column === 'level') {
    goTo('level')
  } else if (column === 'seen') {
    goTo(sort.value === 'last-seen' ? 'first-seen' : 'last-seen')
  }
}

const selectedRows = computed(() => rows.value.filter(row => selected.value.has(rowKey(row))))
const decidableRows = computed(() => selectedRows.value.filter(decides))
const everyShownSelected = computed(() => rows.value.length > 0 && selectedRows.value.length === rows.value.length)

async function more(then?: (page: Queue) => void) {
  const after = meta.value?.next
  if (after === undefined) {
    return
  }
  const mine = epoch
  let firstAdded: number | undefined
  await loadingMore.run(() => fetchQueue(after, then === undefined ? undefined : maxBatch), (page) => {
    if (mine === epoch) {
      firstAdded = rows.value.length
      take(page, rows.value)
      then?.(page)
    }
  })
  // The button that asked for the page leaves with the last one: the focus goes to the first row it added.
  await nextTick()
  if (mine === epoch && firstAdded !== undefined && then === undefined && focusLost()) {
    grid.value?.focusRow(firstAdded)
  }
}

// Up to 100 findings match: the rest is read in one request, so that each row carries its own decision and run.
// The bulk bar keeps the focus when its button leaves, so that this is the page's only part in it.
async function selectAllMatching() {
  await more(() => {
    selected.value = new Set(rows.value.map(rowKey))
  })
}

// A row or a button the focus was on has gone: the grid takes it, else the filter line, so that it is never left on the page's body.
// A toast's Undo is one that goes: it is pressed, answers, and its toast is replaced.
async function settleFocus() {
  await nextTick()
  if (focusLost()) {
    if (grid.value === null) {
      filterBar.value?.focusLine()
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

// Someone decided the finding first: the row says what holds now, as its page reads it (0.1.0).
async function rereadFinding(row: Row, mine: number) {
  try {
    const { data } = await api.GET('/v1/projects/{project}/findings/{finding}', { params: { path: { project: projectOf(row), finding: row.number } } })
    if (data === undefined) {
      throw new Error('the platform answered the finding with nothing')
    }
    if (mine === epoch) {
      patch(new Map([[rowKey(row), rowAfter(rows.value.find(held => rowKey(held) === rowKey(row)) ?? row, data)]]))
    }
  } catch {
    // The row cannot say what holds now: the queue is read again, which shows it.
    if (mine === epoch) {
      await load.reload()
    }
  }
}

// A batch the platform failed may have recorded some of its findings before it did (a failure part-way leaves the ones before it
// recorded), and a batch's Undo refused at a later group has taken back the groups before it: the queue is read again, as a new
// filter reads it (its first page, nothing selected), and the counts with it, so that the page says what was recorded.
function readAgain() {
  selected.value = new Set()
  loadingMore.reset()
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
      fail(conflictToast)
      dialog.value = undefined
      await rereadFinding(row, mine)
      return true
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
  const done = single ? await recordOne(targets[0]!, draft, mine) : await recordMany(targets, draft, mine)
  if (done && mine === epoch) {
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
  <TooltipProvider :delay-duration="300">
    <section class="flex flex-col gap-6">
      <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
        <div class="min-w-0">
          <h1 class="qp-title">
            {{ pageNames.findings }}
          </h1>
          <!-- The line has its room before the list of projects it counts from is read, so that the rows stay where they are. -->
          <p class="mt-1 min-h-5 text-sm text-muted-foreground wrap-anywhere">
            <ShownText v-if="heading" :text="heading" />
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <!-- What leaves the platform is a project's, an archived one's too: across projects there is no one file. -->
          <ExportButton v-if="slug !== undefined && holds('findings.export')" :project="slug" :name="projects.current.value?.name ?? slug" />
          <Button v-if="mayUpload" as-child variant="outline">
            <RouterLink :to="uploadTo">
              <Upload aria-hidden="true" />
              {{ uploadResult }}
            </RouterLink>
          </Button>
        </div>
      </header>

      <!-- Inside a project the bar's switcher says it. -->
      <ProjectsFailed v-if="scope === 'org' && projects.failure.value !== null" :title="projects.failure.value" />

      <section aria-label="The queue" class="qp-sheet text-card-foreground">
        <FilterBar
          ref="filterBar"
          :scope="scope ?? 'project'"
          :profiles="profileOptions"
          :projects="projects.active.value"
          :shown="meta?.shown"
          :total="meta?.total"
          :problem="filterProblem"
        />

        <div v-if="failed" class="p-5">
          <ProblemNotice :message="load.words.value" @reload="load.reload()" />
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
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <ListFilter v-if="!noResult && !noKept" />
                <Upload v-else-if="noResult" />
                <ListFilter v-else />
              </EmptyMedia>
              <EmptyTitle v-if="noResult">
                {{ emptyStates.noResult }}
              </EmptyTitle>
              <EmptyTitle v-else-if="noKept">
                {{ emptyStates.noKept(meta.readRuns, meta.discardedHidden) }}
              </EmptyTitle>
              <EmptyTitle v-else>
                {{ emptyStates.noMatch }}
              </EmptyTitle>
            </EmptyHeader>
            <EmptyContent v-if="noResult ? mayUpload : noKept ? meta.discardedHidden > 0 : filtered">
              <Button v-if="noResult" as-child variant="outline" size="sm">
                <RouterLink :to="uploadTo">
                  {{ uploadResult }}
                </RouterLink>
              </Button>
              <Button v-else-if="noKept" type="button" variant="outline" size="sm" @click="showDiscardedFindings">
                {{ showDiscarded }}
              </Button>
              <Button v-else type="button" variant="outline" size="sm" @click="clearFilters">
                {{ chips.clear }}
              </Button>
            </EmptyContent>
          </Empty>

          <DataTable
            v-else
            ref="grid"
            :columns="columns"
            :rows="rows"
            :row-key="rowKey"
            :total="meta.shown"
            :selectable="mayDecide"
            :selected="selected"
            :label="label"
            :select-label="row => selectFinding(row.number)"
            :sort="sorted"
            @select="selected = $event"
            @sort="sortBy"
            @load-more="more()"
          >
            <template #cell="{ row, column }">
              <ShownText v-if="column.key === 'project'" :text="row.project?.name ?? ''" class="block max-w-28 truncate max-xl:max-w-20 max-sm:max-w-none max-sm:whitespace-normal" />
              <LevelBadge v-else-if="column.key === 'level'" :list="row.list" :level="row.level" />
              <div v-else-if="column.key === 'finding'" class="min-w-0 text-left">
                <Tooltip>
                  <TooltipTrigger as-child>
                    <RouterLink :to="findingTo(row)" class="block truncate leading-6 font-medium text-foreground hover:text-link max-sm:whitespace-normal">
                      <ShownText :text="claimWords(row)" />
                    </RouterLink>
                  </TooltipTrigger>
                  <TooltipContent class="max-w-md">
                    <ShownText :text="claimWords(row)" />
                  </TooltipContent>
                </Tooltip>
                <ShownText :text="place(row.file, row.line, row.rule, row.number)" class="block font-mono text-xs/4 text-muted-foreground [overflow-wrap:anywhere] sm:truncate" />
              </div>
              <ShownText v-else-if="column.key === 'profile'" :text="row.profile" />
              <VotePips v-else-if="column.key === 'votes'" :votes="row.votes" :class="scope === 'org' && 'sm:max-xl:[&_[data-pips]]:hidden'" />
              <JudgementBadge v-else-if="column.key === 'triage'" :judgement="row.judgement" :lifecycle="row.lifecycle" class="border-transparent px-0" />
              <span v-else-if="column.key === 'seen'" class="text-muted-foreground">{{ seenCell(row.firstRun, row.run, row.runs) }}</span>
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
                    <RouterLink :to="findingTo(row)">
                      <FileCode aria-hidden="true" />
                      {{ rowMenu.open(row.number) }}
                    </RouterLink>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </template>
          </DataTable>

          <div class="flex flex-col items-start gap-1 border-t px-5 py-3.5 text-sm text-muted-foreground">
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
        </template>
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
        @act="start($event, decidableRows, false)"
        @clear="clearSelection"
        @select-all="selectAllMatching"
      />

      <template v-if="reasonDialogs.loaded.value">
        <component :is="reasonDialogs.loaded.value.whyFalse" v-model:open="falseOpen" :project="dialogProject" :count="dialogCount" :busy="recording" :refusal="refusal" @record="recordFromDialog" @close-auto-focus="focusAfterDialog" />
        <component :is="reasonDialogs.loaded.value.whyNotExploitable" v-model:open="notExploitableOpen" :project="dialogProject" :count="dialogCount" :busy="recording" :refusal="refusal" @record="recordFromDialog" @close-auto-focus="focusAfterDialog" />
      </template>
    </section>
  </TooltipProvider>
</template>

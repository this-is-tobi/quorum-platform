<script setup lang="ts">
import type { components } from '~/types/api'
import { FolderGit, Plus, Search } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import HowJudgingGoes from '~/components/dashboard/HowJudgingGoes.vue'
import NeedsAttention from '~/components/NeedsAttention.vue'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectRows from '~/components/ProjectRows.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Input } from '~/components/ui/input'
import { Skeleton } from '~/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '~/components/ui/tabs'
import { useArchiving } from '~/composables/useArchiving'
import { failureOf } from '~/composables/useLoad'
import { useOnDemand } from '~/composables/useOnDemand'
import { useOnDemandDialog } from '~/composables/useOnDemandDialog'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useSlowAfter } from '~/composables/useSlowAfter'
import { useStats } from '~/composables/useStats'
import { usePageToasts } from '~/composables/useToast'
import { ApiProblem } from '~/lib/api'
import { loadAddProjectDialog, loadArchiveDialog, loadFirstRun } from '~/lib/project-parts'
import { signInBy } from '~/lib/words/first-run'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { activeTab, addProject, archivedTab, clearSearch, dialogWhat, findingsByProjectWhat, firstStepsWhat, noActive, noMatch, projectsPageTitle, searchProjects, summaryOfAllWhat, waitingHeadline, weekSentences } from '~/lib/words/projects'

/**
 * The first page of the app: every project of the organization as a row, under how many findings wait across them,
 * then what else needs a person and how the judging goes. The rows and the headline count from the shell's list, so
 * that one adds up to the other; the half circles, the week's figures and the findings nobody decided for 14 days are
 * read apart, and each fails alone, though the page's first draw waits for them as it does for the list. The archived
 * projects are on a tab of their own, drawn once there is one, and the search, by name, slug or repository in the
 * browser, once there are too many rows to look through. An admin adds a project in a dialog, which the address
 * `#add-project` opens too, archives one after an alert dialog's question, and restores one at once; anyone else reads.
 * While the organization has no project the page is the first run's, which it stays until the move to the new
 * project's dashboard is made. While the list did not load the page says so and draws no action, since what an admin
 * may do rests on a list that is there.
 *
 * Few visits draw the first run or a dialog, so the code of each is read when it is first needed. The first run that
 * did not load says so under the page's title, with a `Reload`; a dialog that did not says so in a toast, whose
 * `Reload` still opens it, and the focus goes back to what asked.
 */

type Project = components['schemas']['Project']
type Tab = 'active' | 'archived'

const route = useRoute()
const router = useRouter()
const projects = useProjects()
const { can, config } = useSession()
const { restore } = useArchiving()

const searchId = 'projects-search'
// A list of eight rows or fewer is read at a glance: a search over it would be one more thing to pass.
const unsearched = 8
const tab = ref<Tab>('active')
const query = ref('')
const refusal = ref('')

function showTab(next: string | number) {
  if (next === 'active' || next === 'archived') {
    tab.value = next
  }
}

const failed = computed(() => projects.failure.value !== null)
const loading = computed(() => !failed.value && projects.list.value === null)

// True from the submit that adds the first project to the end of the move to its dashboard, so that the figures read
// before the project was there are never drawn.
const firstRunBusy = ref(false)
const welcome = computed(() => !failed.value && (projects.list.value?.length === 0 || firstRunBusy.value))

const firstRun = useOnDemand(firstStepsWhat, loadFirstRun)
watch(welcome, (first) => {
  if (first) {
    void firstRun.ask()
  }
}, { immediate: true })
const firstRunDrawn = firstRun.loaded

const summary = useStats('/v1/stats/summary', () => ({}))
const open = useStats('/v1/stats/open', () => ({ by: 'project' as const }))

// Every figure is of the projects that take results: an archive or a restore changes them, so each part reads again.
const reach = computed(() => projects.list.value === null ? undefined : projects.active.value.map(project => project.slug).join(' '))
watch(reach, (_, before) => {
  if (before !== undefined) {
    void summary.reload()
    void open.reload()
  }
})

const summaryFailure = computed(() => failureOf(summary.error.value, summaryOfAllWhat))
const openFailure = computed(() => failureOf(open.error.value, findingsByProjectWhat))
const reading = computed(() => [summary, open].some(read => read.data.value === null && read.error.value === undefined))

// The first draw waits for the list and both figures, each there or failed. A figure that came after the rows added its
// words above them and lines to them: a row moved under the pointer that was on it, and a menu open on a row followed its
// button, out of the window at worst. Past 300 ms the page is drawn with what it has, so that a slow figure never keeps
// the list away. Once drawn it stays drawn: a figure that failed is neither there nor failed while it is read again. Until
// then the section says so with `data-draw-pending`, which the router waits on before it goes back to a place in the page.
const drawn = ref(false)
const slow = useSlowAfter(() => !drawn.value && !failed.value && (projects.list.value === null || reading.value))
watch(() => projects.list.value !== null && (!reading.value || slow.value), (ready) => {
  if (ready) {
    drawn.value = true
  }
}, { immediate: true })

// What an admin adds with comes with the first draw, and so does the dialog the address asks for: closed, it gives the
// focus back to the button.
const mayAdd = computed(() => drawn.value && !failed.value && can('projects.manage'))

const undecidedOf = (project: Project) => project.counts?.undecided.count ?? 0
const awaitsItsFirstRun = (project: Project) => project.counts !== undefined && project.counts.lastRun === undefined
const byName = (a: Project, b: Project) => a.name.localeCompare(b.name)

const headline = computed(() => waitingHeadline(
  projects.active.value.reduce((sum, project) => sum + undecidedOf(project), 0),
  projects.active.value.filter(project => undecidedOf(project) > 0).length,
  projects.active.value.length,
))

const sentences = computed(() => {
  // Nothing is said while the week is being read, so that a sentence does not change under the eyes.
  if (summary.data.value === null && summary.error.value === undefined) {
    return undefined
  }
  const week = summary.data.value?.runsLast7Days
  return weekSentences(week && { runs: week.count, withGap: week.withGap, storedUnread: week.storedUnread }, projects.active.value.filter(awaitsItsFirstRun).length)
})

const judgedWeek = computed(() => summary.data.value === null ? undefined : { judged: summary.data.value.judgedLast7Days, medianMs: summary.data.value.medianDecisionMs })

// The tabs are there while a project is archived: with the last one restored, the list is the active projects' again.
const hasArchived = computed(() => projects.archived.value.length > 0)
watch(hasArchived, (has) => {
  if (!has) {
    tab.value = 'active'
  }
})
const searchable = computed(() => (projects.list.value?.length ?? 0) > unsearched)

const inTab = computed(() => tab.value === 'active'
  ? projects.active.value.toSorted((a, b) => undecidedOf(b) - undecidedOf(a) || Number(awaitsItsFirstRun(a)) - Number(awaitsItsFirstRun(b)) || byName(a, b))
  : projects.archived.value.toSorted(byName))
const words = computed(() => searchable.value ? query.value.trim() : '')
const shown = computed(() => {
  const wanted = words.value.toLowerCase()
  return wanted === '' ? inTab.value : inTab.value.filter(project => `${project.name} ${project.slug} ${project.repository}`.toLowerCase().includes(wanted))
})

const head = useTemplateRef<InstanceType<typeof PageHead>>('head')
// The project the question is about, and whether it is asked.
const archiving = ref<Project>()
const asking = ref(false)

// What an action that took a row's control away leaves the focus on: that row's button while the row is listed,
// else the search, else the page's title.
function focusRowOrPage(slug: string | undefined) {
  const button = [...document.querySelectorAll<HTMLElement>('[data-actions-of]')].find(candidate => candidate.dataset.actionsOf === slug)
  const held = button ?? document.getElementById(searchId)
  if (held) {
    held.focus()
  } else {
    head.value?.focus()
  }
}

// The question was asked from a row's menu, which has closed.
function focusAfterQuestion(event: Event) {
  event.preventDefault()
  focusRowOrPage(archiving.value?.slug)
}

const { fail, partly, dismiss } = usePageToasts()
const addPart = useOnDemandDialog(dialogWhat, loadAddProjectDialog, { fail, partly, dismiss })
const archivePart = useOnDemandDialog(dialogWhat, loadArchiveDialog, { fail, partly, dismiss })
// A dialog that was read is kept drawn, so that it closes as a dialog does and gives the focus back.
const addDialog = addPart.loaded
const archiveDialog = archivePart.loaded

// The add dialog is the address `#add-project`, so that the switcher opens it. The hash is written with `replace`, so
// Back leaves the page and does not close the dialog; and after an add, the move to the new dashboard is a push, so Back
// from that dashboard comes to `/#add-project` and opens an empty dialog again.
const addWanted = computed(() => mayAdd.value && !welcome.value && route.hash === '#add-project')
const addOpen = ref(false)

function writeHash(hash: '#add-project' | '') {
  void router.replace({ path: route.path, query: route.query, hash })
}

const adding = computed({
  get: () => addOpen.value && addWanted.value,
  set: (opened) => {
    writeHash(opened ? '#add-project' : '')
  },
})

// Also what the toast's `Reload` runs, once the address has lost its hash.
function openAdd() {
  addOpen.value = true
  if (route.hash !== '#add-project') {
    writeHash('#add-project')
  }
}

function focusAddButton() {
  const button = document.querySelector<HTMLElement>('[data-add-project]')
  if (button) {
    button.focus()
  } else {
    head.value?.focus()
  }
}

// The address or a toast's `Reload` may have opened the add dialog, and then what held the focus before it is not there to
// take it back. After an add the page has moved on to the new dashboard, whose focus is not this page's to place.
function focusAfterAdding(event: Event) {
  if (route.name === 'projects') {
    event.preventDefault()
    focusAddButton()
  }
}

let addAwaited = false
async function askForAddDialog() {
  addAwaited = true
  await addPart.ask(openAdd, focusAddButton)
  addAwaited = false
  // The code did not load: the address is left clean, so that the button asks again.
  if (addDialog.value === undefined && route.hash === '#add-project') {
    writeHash('')
  }
}

watch(addWanted, (wanted) => {
  if (wanted) {
    void askForAddDialog()
    return
  }
  addOpen.value = false
  // An address that stops asking leaves the ask on its way. One that has failed keeps its toast's `Reload`.
  if (addAwaited) {
    addPart.cancel()
  }
}, { immediate: true })

function askToArchive(project: Project) {
  archiving.value = project
  // The dialog opens after the row's menu has closed and given the focus back to its button, which the dialog then takes.
  void archivePart.ask(() => {
    asking.value = true
  }, () => focusRowOrPage(project.slug))
}

watch(mayAdd, (may) => {
  if (!may) {
    addPart.cancel()
    archivePart.cancel()
  }
})
onBeforeUnmount(() => {
  addPart.cancel()
  archivePart.cancel()
})

async function restoreProject(project: Project) {
  refusal.value = ''
  try {
    await restore(project)
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  }
  // The restored project leaves the Archived tab, and the menu that held the focus with it.
  await nextTick()
  focusRowOrPage(project.slug)
}

async function clearTheSearch() {
  query.value = ''
  // The button that held the focus gives way to the rows.
  await nextTick()
  document.getElementById(searchId)?.focus()
}
</script>

<template>
  <template v-if="welcome && config">
    <component
      :is="firstRunDrawn"
      v-if="firstRunDrawn"
      v-model:busy="firstRunBusy"
      :is-admin="can('projects.manage')"
      :quorum="config.quorum"
      :sign-in="signInBy(config)"
    />
    <section v-else class="flex flex-col gap-7" :data-loading="firstRun.pending.value ? '' : undefined">
      <PageHead :title="projectsPageTitle" />
      <ProblemNotice v-if="firstRun.error.value !== undefined" :message="firstRun.words.value" @reload="firstRun.ask()" />
      <p v-else-if="firstRun.words.value" role="status" class="text-muted-foreground">
        {{ firstRun.words.value }}
      </p>
    </section>
  </template>
  <section v-else class="flex flex-col gap-11" :data-loading="failed || drawn ? undefined : ''" :data-draw-pending="failed || drawn ? undefined : ''">
    <div class="flex flex-col gap-7">
      <PageHead ref="head" :title="failed || !drawn ? projectsPageTitle : headline">
        <template v-if="!failed && drawn" #lead>
          <p v-if="sentences">
            {{ sentences }}
          </p>
          <ProblemNotice v-if="summaryFailure" :message="summaryFailure" @reload="summary.reload()" />
        </template>
        <template v-if="mayAdd" #actions>
          <Button type="button" data-add-project @click="adding = true">
            <Plus aria-hidden="true" />
            {{ addProject }}
          </Button>
        </template>
      </PageHead>

      <ProjectsFailed v-if="failed" :title="projects.failure.value ?? ''" />

      <!-- Nothing is drawn for a fast load; the skeleton stands where the rows will be. -->
      <Skeleton v-else-if="loading && slow" class="h-40 w-full" />

      <div v-else-if="drawn" class="flex flex-col gap-3.5">
        <p v-if="refusal" role="alert" class="text-destructive text-sm">
          <ShownText :text="refusal" />
        </p>
        <div v-if="hasArchived || searchable" class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
          <Tabs v-if="hasArchived" :model-value="tab" @update:model-value="showTab">
            <TabsList class="cramped:flex-wrap" :aria-label="projectsPageTitle">
              <TabsTrigger value="active">
                {{ activeTab(projects.active.value.length) }}
              </TabsTrigger>
              <TabsTrigger value="archived">
                {{ archivedTab(projects.archived.value.length) }}
              </TabsTrigger>
            </TabsList>
          </Tabs>
          <div v-if="searchable" class="relative ml-auto w-full min-[58.75rem]:w-75">
            <Search class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" aria-hidden="true" />
            <Input :id="searchId" v-model="query" type="search" :placeholder="searchProjects" :aria-label="searchProjects" autocomplete="off" class="pl-9" />
          </div>
        </div>
        <ProblemNotice v-if="openFailure" :message="openFailure" @reload="open.reload()" />

        <section :role="hasArchived ? 'tabpanel' : undefined" :aria-label="hasArchived ? projectsPageTitle : undefined" :data-loading="reading ? '' : undefined" class="qp-sheet text-card-foreground">
          <ProjectRows v-if="shown.length > 0" :projects="shown" :open="open.data.value?.groups" @archive="askToArchive" @restore="restoreProject" />
          <Empty v-else class="border-0">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <Search v-if="words !== ''" />
                <FolderGit v-else />
              </EmptyMedia>
              <EmptyTitle v-if="words !== ''">
                <ShownText :text="noMatch(words)" />
              </EmptyTitle>
              <EmptyTitle v-else>
                {{ noActive }}
              </EmptyTitle>
            </EmptyHeader>
            <EmptyContent v-if="words !== ''">
              <Button type="button" variant="outline" size="sm" @click="clearTheSearch">
                {{ clearSearch }}
              </Button>
            </EmptyContent>
            <EmptyContent v-else-if="mayAdd">
              <Button type="button" variant="outline" size="sm" @click="adding = true">
                {{ addProject }}
              </Button>
            </EmptyContent>
          </Empty>
        </section>
      </div>
    </div>

    <template v-if="!failed && drawn">
      <NeedsAttention :key="reach" :stale="summary.data.value?.noDecisionAfter14Days" />
      <HowJudgingGoes :key="reach" :week="judgedWeek" />
    </template>

    <component :is="addDialog" v-if="addDialog" v-model:open="adding" @close-auto-focus="focusAfterAdding" />
    <component :is="archiveDialog" v-if="archiveDialog && archiving" v-model:open="asking" :project="archiving" @close-auto-focus="focusAfterQuestion" />
  </section>
</template>

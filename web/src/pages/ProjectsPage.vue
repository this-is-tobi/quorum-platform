<script setup lang="ts">
import type { components } from '~/types/api'
import { FolderGit, Plus, Search } from '@lucide/vue'
import { computed, nextTick, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AddProjectDialog from '~/components/AddProjectDialog.vue'
import ArchiveDialog from '~/components/ArchiveDialog.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ProjectTable from '~/components/ProjectTable.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Input } from '~/components/ui/input'
import { Skeleton } from '~/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '~/components/ui/tabs'
import { useArchiving } from '~/composables/useArchiving'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useSlowAfter } from '~/composables/useSlowAfter'
import { ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { activeTab, addProject, anAdminAdds, archivedTab, clearSearch, noActive, noArchived, noMatch, noProjectsTitle, projectsPageTitle, searchProjects } from '~/lib/words/projects'

/**
 * The projects page (the design's 5.2): every project of the organization in a table, the ones that take results and
 * the archived ones on tabs with their counts, searched by name, slug or repository in the browser (a deployment's
 * projects fit one page). An admin adds a project in a dialog, which the address `#add-project` opens too, archives one
 * after an alert dialog's question, and restores one at once; anyone else reads. While the list did not load the page
 * says so and draws no action, since what an admin may do rests on a list that is there.
 */
type Project = components['schemas']['Project']
type Tab = 'active' | 'archived'

const route = useRoute()
const router = useRouter()
const projects = useProjects()
const { can } = useSession()
const { restore } = useArchiving()

const searchId = 'projects-search'
const tab = ref<Tab>('active')
const query = ref('')
const refusal = ref('')

const failed = computed(() => projects.failure.value !== null)
const loading = computed(() => !failed.value && projects.list.value === null)
const slow = useSlowAfter(() => loading.value)
const mayAdd = computed(() => !failed.value && projects.list.value !== null && can('projects.write'))
const none = computed(() => projects.list.value?.length === 0)

const inTab = computed(() => (tab.value === 'active' ? projects.active.value : projects.archived.value).toSorted((a, b) => a.name.localeCompare(b.name)))
const words = computed(() => query.value.trim())
const shown = computed(() => {
  const wanted = words.value.toLowerCase()
  return wanted === '' ? inTab.value : inTab.value.filter(project => `${project.name} ${project.slug} ${project.repository}`.toLowerCase().includes(wanted))
})

// The add dialog is the address `#add-project`, so that the switcher and the overview open it. The hash is written with
// `replace`, so Back leaves the page and does not close the dialog; and after an add, the move to the new dashboard is a
// push, so Back from that dashboard comes to `/projects#add-project` and opens an empty dialog again.
const adding = computed({
  get: () => mayAdd.value && route.hash === '#add-project',
  set: (open) => {
    void router.replace({ path: route.path, query: route.query, hash: open ? '#add-project' : '' })
  },
})

const archiving = ref<Project>()
const asking = ref(false)

async function askToArchive(project: Project) {
  archiving.value = project
  // The row's menu closes first and gives the focus back to its button, which the dialog then takes.
  await nextTick()
  asking.value = true
}

// What an action that took a row's control away leaves the focus on: that row's button while the row is listed,
// else the search.
function focusRowOrSearch(slug: string | undefined) {
  const button = [...document.querySelectorAll<HTMLElement>('[data-actions-of]')].find(candidate => candidate.dataset.actionsOf === slug)
  ;(button ?? document.getElementById(searchId))?.focus()
}

// The question was asked from a row's menu, which has closed.
function focusAfterQuestion(event: Event) {
  event.preventDefault()
  focusRowOrSearch(archiving.value?.slug)
}

async function restoreProject(project: Project) {
  refusal.value = ''
  try {
    await restore(project)
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  }
  // The restored project leaves the Archived tab, and the menu that held the focus with it.
  await nextTick()
  focusRowOrSearch(project.slug)
}

async function clearTheSearch() {
  query.value = ''
  // The button that held the focus gives way to the table.
  await nextTick()
  document.getElementById(searchId)?.focus()
}
</script>

<template>
  <section class="flex flex-col gap-6">
    <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
      <h1 class="text-xl font-semibold tracking-tight">
        {{ projectsPageTitle }}
      </h1>
      <Button v-if="mayAdd" type="button" @click="adding = true">
        <Plus aria-hidden="true" />
        {{ addProject }}
      </Button>
    </header>

    <ProjectsFailed v-if="failed" :title="projects.failure.value ?? ''" />

    <template v-else-if="loading">
      <!-- Nothing is drawn for a fast load; the skeleton stands where the table will be. -->
      <Skeleton v-if="slow" class="h-40 w-full" />
    </template>

    <Empty v-else-if="none" class="rounded-xl border bg-card shadow-xs">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <FolderGit />
        </EmptyMedia>
        <EmptyTitle>{{ noProjectsTitle }}</EmptyTitle>
        <EmptyDescription v-if="!mayAdd">
          {{ anAdminAdds }}
        </EmptyDescription>
      </EmptyHeader>
      <EmptyContent v-if="mayAdd">
        <Button type="button" variant="outline" size="sm" @click="adding = true">
          {{ addProject }}
        </Button>
      </EmptyContent>
    </Empty>

    <template v-else>
      <p v-if="refusal" role="alert" class="text-destructive text-sm">
        <ShownText :text="refusal" />
      </p>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <Tabs v-model="tab">
          <TabsList :aria-label="projectsPageTitle" class="h-10">
            <TabsTrigger value="active" class="px-3">
              {{ activeTab(projects.active.value.length) }}
            </TabsTrigger>
            <TabsTrigger value="archived" class="px-3">
              {{ archivedTab(projects.archived.value.length) }}
            </TabsTrigger>
          </TabsList>
        </Tabs>
        <div class="relative w-full sm:w-72">
          <Search class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" aria-hidden="true" />
          <Input :id="searchId" v-model="query" type="search" :placeholder="searchProjects" :aria-label="searchProjects" autocomplete="off" class="pl-9" />
        </div>
      </div>

      <section role="tabpanel" :aria-label="projectsPageTitle" class="rounded-xl border bg-card text-card-foreground shadow-xs">
        <ProjectTable v-if="shown.length > 0" :projects="shown" variant="list" @archive="askToArchive" @restore="restoreProject" />
        <Empty v-else class="border-0">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Search />
            </EmptyMedia>
            <EmptyTitle v-if="words !== ''">
              <ShownText :text="noMatch(words)" />
            </EmptyTitle>
            <EmptyTitle v-else-if="tab === 'active'">
              {{ noActive }}
            </EmptyTitle>
            <EmptyTitle v-else>
              {{ noArchived }}
            </EmptyTitle>
          </EmptyHeader>
          <EmptyContent v-if="words !== ''">
            <Button type="button" variant="outline" size="sm" @click="clearTheSearch">
              {{ clearSearch }}
            </Button>
          </EmptyContent>
          <EmptyContent v-else-if="tab === 'active' && mayAdd">
            <Button type="button" variant="outline" size="sm" @click="adding = true">
              {{ addProject }}
            </Button>
          </EmptyContent>
        </Empty>
      </section>
    </template>

    <AddProjectDialog v-model:open="adding" />
    <ArchiveDialog v-if="archiving" v-model:open="asking" :project="archiving" @close-auto-focus="focusAfterQuestion" />
  </section>
</template>

<script setup lang="ts">
import type { components } from '~/types/api'
import { Check, ChevronsUpDown, FolderGit, Plus, Search } from '@lucide/vue'
import { ListboxContent, ListboxFilter, ListboxGroup, ListboxGroupLabel, ListboxItem, ListboxItemIndicator, ListboxRoot } from 'reka-ui'
import { computed, ref, useId, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover'
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from '~/components/ui/sidebar'
import { Skeleton } from '~/components/ui/skeleton'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { itemOf, navItems } from '~/lib/nav'
import { shownText } from '~/lib/shown-text'
import { addProject } from '~/lib/words/projects'
import { allProjects, archivedGroup, archivedSub, noProjectMatches, noProjectYet, searchProjects, switcherLabel, switcherSub } from '~/lib/words/shell'

/**
 * The sidebar's project switcher (Decision 16): the current project, or the last visited outside a project's
 * pages, with its default branch and when its last run came; a search over names and slugs; the active projects
 * and then the archived ones; and, once the router has the page, `All projects` and, for an admin, `Add a project`,
 * which opens the add dialog on the projects page. A choice opens the same page
 * of the chosen project when the page is a project's, else the project's dashboard, and is kept as the last
 * visited. While the list did not load, it says so with a `Reload` in its place.
 */
type Listed = components['schemas']['Project']

const route = useRoute()
const router = useRouter()
const projects = useProjects()
const { can } = useSession()
const open = ref(false)
const query = ref('')
const listId = useId()
const now = useNow()

const listed = computed(() => projects.list.value ?? [])
const { active, archived } = projects
const current = projects.current

function sub(project: Listed): string {
  return project.archivedAt === undefined ? switcherSub(project.defaultBranch, project.counts?.lastRun, now.value) : archivedSub
}

const name = computed(() => current.value?.name ?? (listed.value.length > 0 ? switcherLabel : noProjectYet))
const hasProjectsPage = computed(() => router.hasRoute('projects'))

// The page of the project chosen: the one the person is on when it is a project's, else the project's dashboard.
const target = computed(() => {
  const here = itemOf(route.name)
  return navItems.find(item => item.name === here && item.scope === 'project')?.name ?? 'dashboard'
})

// The projects the search keeps: it matches the name or the slug, whatever its case.
const wanted = computed(() => query.value.trim().toLowerCase())
const kept = (projectsOf: Listed[]) => wanted.value === '' ? projectsOf : projectsOf.filter(project => `${project.name} ${project.slug}`.toLowerCase().includes(wanted.value))
const groups = computed(() => [
  { key: 'active', heading: '', projects: kept(active.value) },
  { key: 'archived', heading: archivedGroup, projects: kept(archived.value) },
].filter(group => group.projects.length > 0))
const matching = computed(() => groups.value.length > 0)
const itemClass = 'data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground relative flex cursor-default items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-hidden select-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*=\'size-\'])]:size-4'

// A search belongs to the opening it was typed in.
watch(open, (isOpen) => {
  if (!isOpen) {
    query.value = ''
  }
})

function choose(value: unknown) {
  if (typeof value !== 'string') {
    return
  }
  open.value = false
  projects.remember(value)
  void router.push({ name: target.value, params: { project: value } })
}
</script>

<template>
  <div class="px-2 pb-2">
    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" class="group-data-[collapsible=icon]:hidden" />
    <SidebarMenu v-else>
      <SidebarMenuItem>
        <Popover v-model:open="open">
          <PopoverTrigger as-child :disabled="projects.list.value === null">
            <SidebarMenuButton size="lg" :tooltip="shownText(name)" :aria-label="projects.list.value === null ? switcherLabel : undefined">
              <template v-if="projects.list.value === null">
                <Skeleton class="size-8 shrink-0 rounded-lg" />
                <span class="grid flex-1 gap-1.5 group-data-[collapsible=icon]:hidden">
                  <Skeleton class="h-3 w-24" />
                  <Skeleton class="h-3 w-16" />
                </span>
              </template>
              <template v-else>
                <span class="grid size-8 shrink-0 place-items-center rounded-lg" :class="current ? 'bg-primary text-primary-foreground' : 'bg-muted text-muted-foreground'">
                  <FolderGit class="size-4" aria-hidden="true" />
                </span>
                <span class="grid min-w-0 flex-1 text-left leading-tight group-data-[collapsible=icon]:sr-only">
                  <ShownText :text="name" class="truncate font-semibold" />
                  <ShownText v-if="current" :text="sub(current)" class="text-muted-foreground truncate text-xs/4" />
                </span>
                <ChevronsUpDown class="text-muted-foreground ml-auto size-4 shrink-0 group-data-[collapsible=icon]:hidden" aria-hidden="true" />
              </template>
            </SidebarMenuButton>
          </PopoverTrigger>
          <PopoverContent class="w-64 overflow-hidden p-0" align="start" :aria-label="switcherLabel">
            <!-- A popup of three parts: the search, the list that holds the projects and nothing else (a listbox owns options and groups), and the links. -->
            <!-- `replace`, not Reka's default `toggle`: choosing the project that is checked already keeps it chosen, and closes the popup. -->
            <!-- The popup's own focus scope puts the focus in the search as it opens. The filter's `auto-focus` is left off: it focuses again in a timer one millisecond later, which a busy page delays, and a Tab pressed before it fires lands on a link and is pulled back to the search. -->
            <ListboxRoot :model-value="current?.slug" selection-behavior="replace" highlight-on-hover @update:model-value="choose">
              <div class="flex h-9 items-center gap-2 border-b px-3">
                <Search class="size-4 shrink-0 opacity-50" aria-hidden="true" />
                <ListboxFilter
                  v-model="query"
                  role="combobox"
                  aria-expanded="true"
                  aria-autocomplete="list"
                  :aria-controls="matching ? listId : undefined"
                  :placeholder="searchProjects"
                  :aria-label="searchProjects"
                  autocomplete="off"
                  class="placeholder:text-muted-foreground flex h-10 w-full rounded-md bg-transparent py-3 text-sm outline-hidden"
                />
              </div>
              <ListboxContent v-if="matching" :id="listId" :aria-label="switcherLabel" class="max-h-[300px] scroll-py-1 overflow-x-hidden overflow-y-auto p-1">
                <ListboxGroup v-for="group in groups" :key="group.key" class="p-0">
                  <ListboxGroupLabel v-if="group.heading" class="text-muted-foreground px-2 py-1.5 text-xs font-medium">
                    {{ group.heading }}
                  </ListboxGroupLabel>
                  <ListboxItem v-for="project in group.projects" :key="project.slug" :value="project.slug" :class="itemClass">
                    <span class="grid min-w-0 flex-1">
                      <ShownText :text="project.name" class="truncate" :class="group.key === 'archived' ? 'text-muted-foreground' : 'font-medium'" />
                      <ShownText :text="sub(project)" class="text-muted-foreground truncate text-xs/4" />
                    </span>
                    <ListboxItemIndicator class="ml-auto">
                      <Check aria-hidden="true" />
                    </ListboxItemIndicator>
                  </ListboxItem>
                </ListboxGroup>
              </ListboxContent>
              <p v-else class="px-2 py-6 text-center text-sm">
                {{ noProjectMatches }}
              </p>
            </ListboxRoot>
            <template v-if="hasProjectsPage">
              <div class="bg-border h-px" role="separator" />
              <div class="p-1">
                <RouterLink :to="{ name: 'projects' }" class="text-foreground hover:bg-accent flex items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:no-underline" @click="open = false">
                  <FolderGit class="text-muted-foreground size-4" aria-hidden="true" />
                  {{ allProjects }}
                </RouterLink>
                <RouterLink v-if="can('projects.manage')" :to="{ name: 'projects', hash: '#add-project' }" class="text-foreground hover:bg-accent flex items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:no-underline" @click="open = false">
                  <Plus class="text-muted-foreground size-4" aria-hidden="true" />
                  {{ addProject }}
                </RouterLink>
              </div>
            </template>
          </PopoverContent>
        </Popover>
      </SidebarMenuItem>
    </SidebarMenu>
  </div>
</template>

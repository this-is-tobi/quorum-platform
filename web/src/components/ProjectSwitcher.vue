<script setup lang="ts">
import type { components } from '~/types/api'
import { Check, ChevronDown, FolderGit, Plus, Search } from '@lucide/vue'
import { ListboxContent, ListboxFilter, ListboxGroup, ListboxGroupLabel, ListboxItem, ListboxItemIndicator, ListboxRoot } from 'reka-ui'
import { computed, ref, useId, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover'
import { Skeleton } from '~/components/ui/skeleton'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { itemOf, navItems } from '~/lib/nav'
import { addProject } from '~/lib/words/projects'
import { allProjects, archivedGroup, archivedSub, noProjectMatches, noProjectYet, searchProjects, switcherLabel, switcherSub } from '~/lib/words/shell'

/**
 * The project's switcher, beside the brand in the bar (Decision 16): the current project's name, cut short when the bar
 * has no room for it, and then whole in a tooltip, which opens a search over names and slugs; the active projects and then the archived ones, each
 * with its default branch and when its last run came; and, once the router has the page, `All projects` and, for an
 * admin, `Add a project`, which opens the add dialog on the projects page. A choice opens the same page of the chosen
 * project when the page is one, else its dashboard, and is kept as the last visited. While the list did not load, it
 * says so with a `Reload` in its place.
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

const trigger = useTemplateRef<HTMLElement>('triggerElement')
const telling = ref(false)
// The tooltip says what the bar cuts off, and so nothing about a name the button holds.
function tell(wanted: boolean) {
  telling.value = wanted && trigger.value !== null && trigger.value.scrollWidth > trigger.value.clientWidth
}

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
  <ProjectsFailed v-if="projects.failure.value !== null" bare :title="projects.failure.value" class="min-w-0 py-2" />
  <TooltipProvider v-else :delay-duration="300">
    <Popover v-model:open="open">
      <Tooltip :open="telling && !open" @update:open="tell">
        <TooltipTrigger as-child>
          <PopoverTrigger as-child :disabled="projects.list.value === null">
            <button ref="triggerElement" type="button" data-project-switcher :aria-label="projects.list.value === null ? switcherLabel : undefined" class="hover:bg-accent aria-expanded:bg-accent relative block min-h-8 min-w-0 max-w-full truncate rounded-full pr-7 pl-2 text-left font-bold">
              <Skeleton v-if="projects.list.value === null" class="inline-block h-3.5 w-24 align-middle" />
              <template v-else>
                <ShownText :text="name" />
                <ChevronDown class="text-muted-foreground absolute top-1/2 right-2 size-4 -translate-y-1/2" aria-hidden="true" />
              </template>
            </button>
          </PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent class="max-w-xs wrap-anywhere">
          <ShownText :text="name" />
        </TooltipContent>
      </Tooltip>
      <PopoverContent class="flex w-64 flex-col overflow-x-hidden p-0" align="start" :aria-label="switcherLabel">
        <!-- A popup of three parts: the search, the list that holds the projects and nothing else (a listbox owns options and groups), and the links. -->
        <!-- Where the window has no room for all of it, the list is what shrinks and scrolls, down to a row, and then the popup: the three parts are its own children. -->
        <!-- `replace`, not Reka's default `toggle`: choosing the project that is checked already keeps it chosen, and closes the popup. -->
        <!-- The popup's own focus scope puts the focus in the search as it opens. The filter's `auto-focus` is left off: it focuses again in a timer one millisecond later, which a busy page delays, and a Tab pressed before it fires lands on a link and is pulled back to the search. -->
        <ListboxRoot class="contents" :model-value="current?.slug" selection-behavior="replace" highlight-on-hover @update:model-value="choose">
          <!-- The popup clips to its box, and the field's focus ring stands 5 px out of the field: the row leaves it the room. -->
          <div class="flex h-12 shrink-0 items-center gap-2 border-b px-3">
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
              class="placeholder:text-muted-foreground flex h-9 w-full rounded-md bg-transparent text-sm outline-hidden"
            />
          </div>
          <ListboxContent v-if="matching" :id="listId" :aria-label="switcherLabel" class="max-h-75 min-h-14 scroll-py-1 overflow-x-hidden overflow-y-auto p-1">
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
          <p v-else class="shrink-0 px-2 py-6 text-center text-sm">
            {{ noProjectMatches }}
          </p>
        </ListboxRoot>
        <template v-if="hasProjectsPage">
          <div class="bg-border h-px shrink-0" role="separator" />
          <div class="shrink-0 p-1">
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
  </TooltipProvider>
</template>

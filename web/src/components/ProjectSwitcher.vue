<script setup lang="ts">
import type { components } from '~/types/api'
import { Check, ChevronsUpDown, FolderGit, Plus } from '@lucide/vue'
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Combobox, ComboboxAnchor, ComboboxEmpty, ComboboxGroup, ComboboxInput, ComboboxItem, ComboboxItemIndicator, ComboboxList, ComboboxSeparator, ComboboxTrigger, ComboboxViewport } from '~/components/ui/combobox'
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

function choose(value: unknown) {
  if (typeof value !== 'string') {
    return
  }
  projects.remember(value)
  void router.push({ name: target.value, params: { project: value } })
}
</script>

<template>
  <div class="px-2 pb-2">
    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" class="group-data-[collapsible=icon]:hidden" />
    <SidebarMenu v-else>
      <SidebarMenuItem>
        <Combobox v-model:open="open" :model-value="current?.slug" @update:model-value="choose">
          <ComboboxAnchor as-child>
            <ComboboxTrigger as-child :disabled="projects.list.value === null">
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
            </ComboboxTrigger>
          </ComboboxAnchor>
          <ComboboxList class="w-64" align="start">
            <ComboboxInput :placeholder="searchProjects" :aria-label="searchProjects" />
            <ComboboxViewport class="p-1">
              <ComboboxEmpty>{{ noProjectMatches }}</ComboboxEmpty>
              <ComboboxGroup v-if="active.length > 0" class="p-0">
                <ComboboxItem v-for="project in active" :key="project.slug" :value="project.slug" :text-value="`${project.name} ${project.slug}`">
                  <span class="grid min-w-0 flex-1">
                    <ShownText :text="project.name" class="truncate font-medium" />
                    <ShownText :text="sub(project)" class="text-muted-foreground truncate text-xs/4" />
                  </span>
                  <ComboboxItemIndicator><Check aria-hidden="true" /></ComboboxItemIndicator>
                </ComboboxItem>
              </ComboboxGroup>
              <ComboboxGroup v-if="archived.length > 0" :heading="archivedGroup" class="p-0">
                <ComboboxItem v-for="project in archived" :key="project.slug" :value="project.slug" :text-value="`${project.name} ${project.slug}`">
                  <span class="grid min-w-0 flex-1">
                    <ShownText :text="project.name" class="text-muted-foreground truncate" />
                    <ShownText :text="sub(project)" class="text-muted-foreground truncate text-xs/4" />
                  </span>
                  <ComboboxItemIndicator><Check aria-hidden="true" /></ComboboxItemIndicator>
                </ComboboxItem>
              </ComboboxGroup>
            </ComboboxViewport>
            <template v-if="hasProjectsPage">
              <ComboboxSeparator />
              <div class="p-1">
                <RouterLink :to="{ name: 'projects' }" class="text-foreground hover:bg-accent flex items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:no-underline" @click="open = false">
                  <FolderGit class="text-muted-foreground size-4" aria-hidden="true" />
                  {{ allProjects }}
                </RouterLink>
                <RouterLink v-if="can('projects.write')" :to="{ name: 'projects', hash: '#add-project' }" class="text-foreground hover:bg-accent flex items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:no-underline" @click="open = false">
                  <Plus class="text-muted-foreground size-4" aria-hidden="true" />
                  {{ addProject }}
                </RouterLink>
              </div>
            </template>
          </ComboboxList>
        </Combobox>
      </SidebarMenuItem>
    </SidebarMenu>
  </div>
</template>

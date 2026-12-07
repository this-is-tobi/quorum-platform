<script setup lang="ts">
import type { NavItem } from '~/lib/nav'
import { X } from '@lucide/vue'
import { computed, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import BrandMark from '~/components/BrandMark.vue'
import ProjectSwitcher from '~/components/ProjectSwitcher.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarGroupContent, SidebarGroupLabel, SidebarHeader, SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from '~/components/ui/sidebar'
import { Tooltip, TooltipContent, TooltipTrigger } from '~/components/ui/tooltip'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { itemOf, navItems } from '~/lib/nav'
import { administrationLabel, closeMenu, mainNavLabel, navTooltip, organizationLabel, platformVersion, productName, readsQuorum, undecidedHidden } from '~/lib/words/shell'
import { count } from '~/lib/words/values'

/**
 * The shell's sidebar (Decision 16): the brand, the project switcher, the groups of `nav.ts` (the
 * organization's, the current project's, and an admin's administration), and the releases of quorum the
 * platform reads at its foot, with its own version in a tooltip. Collapsed to its icons, every item shows its
 * name in a tooltip; under 1,024 px it is a sheet from the left, which a choice of a page closes.
 */
const route = useRoute()
const session = useSession()
const projects = useProjects()
const { isMobile, setOpenMobile } = useSidebar()

const me = session.me
const here = computed(() => itemOf(route.name))

interface Group {
  key: string
  label: string
  items: readonly NavItem[]
  shownAsWritten: boolean
}

const groups = computed<Group[]>(() => {
  if (!me.value?.role) {
    return []
  }
  const of = (scope: NavItem['scope']) => navItems.filter(item => item.scope === scope)
  const project = projects.current.value
  return [
    { key: 'org', label: organizationLabel, items: of('org'), shownAsWritten: false },
    ...(project ? [{ key: 'project', label: project.name, items: of('project'), shownAsWritten: true }] : []),
    ...(me.value.role === 'admin' ? [{ key: 'admin', label: administrationLabel, items: of('admin'), shownAsWritten: false }] : []),
  ]
})

function target(item: NavItem) {
  return item.scope === 'project' ? { name: item.name, params: { project: projects.current.value?.slug ?? '' } } : { name: item.name }
}

// Only the queue's item carries a figure, from the project list's own count.
function figure(item: NavItem): number | undefined {
  return item.count === 'undecided' ? projects.current.value?.counts?.undecided.count : undefined
}

// A page chosen, by any link, closes the sheet.
watch(() => route.fullPath, () => setOpenMobile(false))
</script>

<template>
  <Sidebar collapsible="icon">
    <SidebarHeader class="h-12 flex-row items-center gap-2 px-4 py-0 group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:px-0">
      <RouterLink :to="{ name: 'overview' }" class="text-foreground flex min-h-6 items-center gap-2.5 font-semibold tracking-tight whitespace-nowrap hover:no-underline">
        <BrandMark />
        <span class="group-data-[collapsible=icon]:hidden">{{ productName }}</span>
      </RouterLink>
      <Button v-if="isMobile" type="button" variant="ghost" size="icon-sm" class="ml-auto" :aria-label="closeMenu" @click="setOpenMobile(false)">
        <X aria-hidden="true" />
      </Button>
    </SidebarHeader>

    <ProjectSwitcher />

    <SidebarContent>
      <nav :aria-label="mainNavLabel" class="flex flex-col gap-2">
        <SidebarGroup v-for="group in groups" :key="group.key">
          <SidebarGroupLabel class="text-muted-foreground h-7 text-xs/4 tracking-wide uppercase">
            <ShownText v-if="group.shownAsWritten" :text="group.label" class="truncate" />
            <template v-else>
              {{ group.label }}
            </template>
          </SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="item in group.items" :key="item.name">
                <SidebarMenuButton
                  as-child
                  :is-active="here === item.name"
                  :tooltip="navTooltip(item.label, figure(item))"
                  class="data-[active=true]:bg-selected data-[active=true]:before:bg-link relative data-[active=true]:before:absolute data-[active=true]:before:inset-y-1.5 data-[active=true]:before:left-0 data-[active=true]:before:w-0.5 data-[active=true]:before:rounded-full data-[active=true]:before:content-['']"
                >
                  <RouterLink :to="target(item)" :aria-current="here === item.name ? 'page' : undefined" class="text-foreground hover:no-underline">
                    <component :is="item.icon" aria-hidden="true" />
                    <span>{{ item.label }}</span>
                    <span v-if="figure(item) !== undefined" class="bg-muted text-muted-foreground ml-auto min-w-5.5 rounded-full px-1.5 py-0.5 text-center text-xs/4 font-medium tabular-nums group-data-[collapsible=icon]:hidden">
                      {{ count(figure(item) ?? 0) }}<span class="sr-only">{{ undecidedHidden }}</span>
                    </span>
                  </RouterLink>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </nav>
    </SidebarContent>

    <SidebarFooter class="border-t px-4 py-3 group-data-[collapsible=icon]:hidden">
      <Tooltip v-if="session.config.value">
        <TooltipTrigger as-child>
          <p tabindex="0" class="text-muted-foreground w-fit text-xs/4 whitespace-nowrap">
            {{ readsQuorum(session.config.value.quorum.first, session.config.value.quorum.last) }}
          </p>
        </TooltipTrigger>
        <TooltipContent side="top" align="start">
          {{ platformVersion(session.config.value.version) }}
        </TooltipContent>
      </Tooltip>
    </SidebarFooter>
  </Sidebar>
</template>

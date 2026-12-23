<script setup lang="ts">
import { computed, defineAsyncComponent, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import AppSidebar from '~/components/AppSidebar.vue'
import PersonMenu from '~/components/PersonMenu.vue'
import ShownText from '~/components/ShownText.vue'
import SidebarToggle from '~/components/SidebarToggle.vue'
import { Breadcrumb, BreadcrumbEllipsis, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator } from '~/components/ui/breadcrumb'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { Separator } from '~/components/ui/separator'
import { SidebarProvider } from '~/components/ui/sidebar'
import { useDocumentTitle } from '~/composables/useDocumentTitle'
import { useProjects } from '~/composables/useProjects'
import { useRefreshWhenStale } from '~/composables/useRefreshWhenStale'
import { holdsRole, useSession } from '~/composables/useSession'
import { breadcrumbLabel, earlierPages, skipToPage } from '~/lib/words/shell'
import { crumbsOf } from '~/router'

/**
 * The frame of every signed-in page (Decision 16): the sidebar, a sticky header with the sidebar's button, the
 * breadcrumbs and the person's menu, and the page in a main region up to 1,440 px wide. It loads the list of
 * projects, for the sidebar, the switcher and the pages to read, and reads them again, quietly, on each page it
 * reaches and when the tab comes back to a list more than 5 minutes old, so that the counts of the sidebar and the
 * switcher follow what was uploaded and decided. It names the document by the breadcrumbs. Under 640 px the
 * header holds the page and its parent, and the crumbs before the parent are one ellipsis away in a menu: drawn by the
 * stylesheet and not by a measure, so that nothing flashes, and the crumbs stay in the page for the document's title.
 * The pages of an archived project open with its banner, but its upload page, which says it itself.
 */
// Only the pages of an archived project draw the banner: its code is read when the first of them opens.
const ArchiveBanner = defineAsyncComponent(() => import('~/components/ArchiveBanner.vue'))

const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const main = useTemplateRef<HTMLElement>('main')

useDocumentTitle()

// The projects the person may read name the frame; a person with no role reads none.
watch(() => holdsRole(session.me.value), (holds) => {
  if (holds) {
    void projects.load()
  }
}, { immediate: true })

// A person whose roles were on projects alone, and whose list has none left, may have lost the last: who is signed in is
// asked again, and the guard sends one who holds nothing any more to the page that says so.
watch(projects.list, async (list) => {
  if (list?.length === 0 && session.me.value?.role === '') {
    await session.reload()
    if (!holdsRole(session.me.value)) {
      await router.replace({ name: 'no-role' })
    }
  }
})

// Revalidated as SWR and TanStack Query do: on each page reached and when the tab comes back, keeping what is shown.
watch(() => route.path, () => {
  if (holdsRole(session.me.value)) {
    void projects.refresh()
  }
})
useRefreshWhenStale(() => projects.readAt.value, () => void projects.refresh(), () => projects.refreshing.value)

// The project in the address is the one visited last, which the pages that are no project's name.
watch([() => route.params.project, projects.list], ([slug, list]) => {
  if (typeof slug === 'string' && list?.some(project => project.slug === slug)) {
    projects.remember(slug)
  }
}, { immediate: true })

// The banner of an archived project stands on each of its pages, and on no other: the upload page's own sentence
// says it there, with the same `Restore`.
const archivedProject = computed(() => {
  const slug = route.params.project
  const project = typeof slug === 'string' ? projects.list.value?.find(candidate => candidate.slug === slug) : undefined
  return project?.archivedAt === undefined ? undefined : project
})
const banner = computed(() => route.name === 'upload' ? undefined : archivedProject.value)

// A restore from the banner takes the banner, and the button that held the focus, away: the page's content, whose
// first element was the banner, takes it, unless the person has moved it since.
watch(archivedProject, (now, before) => {
  if (before !== undefined && now === undefined && (document.activeElement === document.body || document.activeElement === null)) {
    main.value?.focus()
  }
}, { flush: 'post' })

const crumbs = computed(() => crumbsOf(route))
// Under 640 px the trail keeps its parent and the page, and folds the crumbs before the parent behind an ellipsis.
const folded = computed(() => Math.max(0, crumbs.value.length - 2))
const earlier = computed(() => crumbs.value.slice(0, folded.value).flatMap(crumb => crumb.to ? [{ label: crumb.label, to: crumb.to }] : []))

// A link of the page is not a route: the browser would add `#main` to the address, so the focus is moved by hand.
function skip() {
  main.value?.focus()
}
</script>

<template>
  <SidebarProvider>
    <a href="#main" class="bg-primary text-primary-foreground focus:ring-ring absolute top-2 left-2 z-100 -translate-y-16 rounded-md px-3 py-2 text-sm font-medium focus:translate-y-0 focus:ring-2 focus:outline-none" @click.prevent="skip">
      {{ skipToPage }}
    </a>
    <AppSidebar />
    <div class="flex min-w-0 flex-1 flex-col">
      <header class="bg-background/90 sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b pr-4 pl-3 backdrop-blur-sm backdrop-saturate-150">
        <SidebarToggle />
        <Separator orientation="vertical" class="mx-1 data-[orientation=vertical]:h-4" />
        <Breadcrumb :aria-label="breadcrumbLabel" class="min-w-0 flex-1">
          <BreadcrumbList class="flex-nowrap gap-1.5 sm:gap-1.5">
            <BreadcrumbItem v-if="earlier.length > 0" class="sm:hidden">
              <DropdownMenu>
                <DropdownMenuTrigger as-child>
                  <button type="button" :aria-label="earlierPages" class="hover:bg-accent hover:text-foreground data-[state=open]:bg-accent inline-flex size-6 items-center justify-center rounded-md">
                    <BreadcrumbEllipsis class="size-6" />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start">
                  <DropdownMenuItem v-for="(crumb, index) in earlier" :key="index" as-child>
                    <RouterLink :to="crumb.to">
                      <ShownText :text="crumb.label" />
                    </RouterLink>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </BreadcrumbItem>
            <template v-for="(crumb, index) in crumbs" :key="index">
              <BreadcrumbSeparator v-if="index > 0" :class="index < folded && 'max-sm:hidden'" />
              <!-- The page's word stays whole beside a long name before it, but for a name as long as the trail itself: that leaves
                   the room the ellipsis, the separators and the least of the crumb before it take. -->
              <BreadcrumbItem :class="[index < folded ? 'min-w-0 max-sm:hidden' : 'min-w-0', index === crumbs.length - 1 && 'max-w-[calc(100%-6.25rem)] shrink-0']">
                <BreadcrumbLink v-if="crumb.to" as-child>
                  <RouterLink :to="crumb.to" class="text-muted-foreground hover:text-foreground inline-flex min-h-6 min-w-6 items-center truncate hover:no-underline">
                    <ShownText :text="crumb.label" />
                  </RouterLink>
                </BreadcrumbLink>
                <BreadcrumbPage v-else class="truncate font-medium">
                  <ShownText :text="crumb.label" />
                </BreadcrumbPage>
              </BreadcrumbItem>
            </template>
          </BreadcrumbList>
        </Breadcrumb>
        <PersonMenu />
      </header>
      <main id="main" ref="main" tabindex="-1" class="mx-auto w-full max-w-360 flex-1 px-4 pt-6 pb-12 sm:px-8">
        <ArchiveBanner v-if="banner" :project="banner" />
        <slot />
      </main>
    </div>
  </SidebarProvider>
</template>

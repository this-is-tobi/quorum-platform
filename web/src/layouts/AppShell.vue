<script setup lang="ts">
import { computed, defineAsyncComponent, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import TopBar from '~/components/TopBar.vue'
import { useDocumentTitle } from '~/composables/useDocumentTitle'
import { useProjects } from '~/composables/useProjects'
import { useRefreshWhenStale } from '~/composables/useRefreshWhenStale'
import { holdsRole, useSession } from '~/composables/useSession'
import { skipToPage } from '~/lib/words/shell'

/**
 * The frame of every signed-in page (Decision 16): the bar at the top, and the page in a main region of the bar's width. It
 * loads the list of projects, for the bar, the switcher and the pages to read, and reads them again, quietly, on each page it
 * reaches and when the tab comes back to a list more than 5 minutes old, so that the count of the bar and the switcher follow
 * what was uploaded and decided. It names the document by the page's crumbs. The pages of an archived project open with its
 * banner, but its upload page, which says it itself.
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

// The project in the address is the one visited last, whose upload `/upload` goes to.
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

// A link of the page is not a route: the browser would add `#main` to the address, so the focus is moved by hand.
function skip() {
  main.value?.focus()
}
</script>

<template>
  <a href="#main" class="bg-primary text-primary-foreground focus:ring-ring absolute top-2 left-2 z-100 -translate-y-16 rounded-md px-3 py-2 text-sm font-medium focus:translate-y-0 focus:ring-2 focus:outline-none" @click.prevent="skip">
    {{ skipToPage }}
  </a>
  <TopBar />
  <main id="main" ref="main" tabindex="-1" class="mx-auto w-full max-w-316 px-8 pt-6 pb-20 max-[58.75rem]:px-4.5 cramped:px-2">
    <ArchiveBanner v-if="banner" class="mb-6" :project="banner" />
    <slot />
  </main>
</template>

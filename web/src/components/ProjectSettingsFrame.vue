<script setup lang="ts">
import type { useAddressProject } from '~/composables/useAddressProject'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Skeleton } from '~/components/ui/skeleton'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { lookingForProject, projectUnchecked, unknownProject } from '~/lib/words/dashboard'
import { settingsWords } from '~/lib/words/projects'
import { goToOverview } from '~/lib/words/shell'
import { settingsPages } from '~/lib/words/teams'

/**
 * What the pages of a project's settings share, its details and its members: the heading, the links from one to the other for a
 * person who may read who holds what on the project, and what is said in place of the page while the list of projects does not
 * hold the address's. A project the list does not hold yet is waited for before it is said unknown, as the dashboard does,
 * and never is another drawn in its place. The page asks for the project (`useAddressProject`) and gives what it knows of it.
 */
const props = defineProps<{ slug: string, address: ReturnType<typeof useAddressProject> }>()

const projects = useProjects()
const { can } = useSession()
const state = computed(() => props.address.state.value)
const slow = computed(() => props.address.slow.value)
const tab = 'text-foreground dark:text-muted-foreground dark:aria-[current=page]:text-foreground aria-[current=page]:bg-background dark:aria-[current=page]:bg-input/30 inline-flex h-full items-center rounded-md px-2 text-sm font-medium hover:no-underline aria-[current=page]:shadow-sm'
</script>

<template>
  <section class="flex flex-col gap-6">
    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />

    <section v-else-if="state === 'unknown'" class="flex flex-col items-start gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="unknownProject(slug)" />
      </h1>
      <Button as-child variant="outline" size="sm">
        <RouterLink :to="{ name: 'overview' }">
          {{ goToOverview }}
        </RouterLink>
      </Button>
    </section>

    <section v-else-if="state === 'unread'" class="flex flex-col gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <ProblemNotice :message="projectUnchecked(slug)" @reload="address.check()" />
    </section>

    <section v-else-if="state === 'looking'" class="flex flex-col gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="slow" :text="lookingForProject(slug)" />
      </p>
      <Skeleton v-if="slow" class="h-24 w-full max-w-3xl" />
    </section>

    <Skeleton v-else-if="state === 'loading' && slow" class="h-40 w-full max-w-3xl" />

    <template v-else-if="state === 'found'">
      <header class="flex flex-col items-start gap-4">
        <h1 class="text-xl font-semibold tracking-tight">
          {{ settingsWords.title }}
        </h1>
        <nav v-if="can('members.read', slug)" :aria-label="settingsPages.label" class="bg-muted inline-flex h-9 w-fit items-center rounded-lg p-0.75">
          <RouterLink :to="{ name: 'project-settings', params: { project: slug } }" :class="tab">
            {{ settingsPages.details }}
          </RouterLink>
          <RouterLink :to="{ name: 'project-members', params: { project: slug } }" :class="tab">
            {{ settingsPages.members }}
          </RouterLink>
        </nav>
      </header>

      <slot />
    </template>
  </section>
</template>

<script setup lang="ts">
import type { useAddressProject } from '~/composables/useAddressProject'
import { RouterLink } from 'vue-router'
import ProjectFrame from '~/components/ProjectFrame.vue'
import { useSession } from '~/composables/useSession'
import { settingsWords } from '~/lib/words/projects'
import { settingsPages } from '~/lib/words/teams'

/**
 * What the pages of a project's settings share, its details and its members: the heading, and the links from one to the other for a
 * person who may read who holds what on the project. `ProjectFrame` says what the list of projects does not hold.
 */
defineProps<{ slug: string, address: ReturnType<typeof useAddressProject> }>()

const { can } = useSession()
// The links wear the look of the kit's tabs (`ui/tabs`): the current page is told by its edge and weight.
const tab = 'text-muted-foreground hover:text-foreground aria-[current=page]:border-input aria-[current=page]:bg-card aria-[current=page]:text-foreground inline-flex min-h-9 items-center rounded-full border-[1.5px] border-transparent px-3.5 text-sm font-medium hover:no-underline aria-[current=page]:font-[650] forced-colors:border-[Canvas] forced-colors:aria-[current=page]:border-[Highlight]'
</script>

<template>
  <ProjectFrame :slug="slug" :address="address">
    <header class="flex flex-col items-start gap-4">
      <h1 class="qp-title">
        {{ settingsWords.title }}
      </h1>
      <nav v-if="can('members.read', slug)" :aria-label="settingsPages.label" class="flex flex-wrap gap-0.5">
        <RouterLink :to="{ name: 'project-settings', params: { project: slug } }" :class="tab">
          {{ settingsPages.details }}
        </RouterLink>
        <RouterLink :to="{ name: 'project-members', params: { project: slug } }" :class="tab">
          {{ settingsPages.members }}
        </RouterLink>
      </nav>
    </header>

    <slot />
  </ProjectFrame>
</template>

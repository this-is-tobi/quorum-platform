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
const tab = 'text-foreground dark:text-muted-foreground dark:aria-[current=page]:text-foreground aria-[current=page]:bg-background dark:aria-[current=page]:bg-input/30 inline-flex h-full items-center rounded-md px-2 text-sm font-medium hover:no-underline aria-[current=page]:shadow-sm'
</script>

<template>
  <ProjectFrame :slug="slug" :address="address">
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
  </ProjectFrame>
</template>

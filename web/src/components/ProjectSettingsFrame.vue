<script setup lang="ts">
import type { useAddressProject } from '~/composables/useAddressProject'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import PageHead from '~/components/PageHead.vue'
import ProjectFrame from '~/components/ProjectFrame.vue'
import { useSession } from '~/composables/useSession'
import { settingsWords } from '~/lib/words/projects'
import { settingsPages } from '~/lib/words/teams'

/**
 * What the pages of a project's settings share, the project's own and its members': the heading, and an index of the two
 * for a person who may read who holds what on the project, at the left from 940 pixels and in a row above below.
 * `ProjectFrame` says what the list of projects does not hold.
 */
const props = defineProps<{ slug: string, address: ReturnType<typeof useAddressProject> }>()

const { can } = useSession()
const indexed = computed(() => can('members.read', props.slug))
// The current page is told by its fill, its weight and, where colours are few, its edge.
const entry = 'text-muted-foreground hover:text-foreground aria-[current=page]:bg-card aria-[current=page]:text-foreground inline-flex min-h-9 items-center rounded-full border border-transparent px-3.5 font-medium hover:no-underline aria-[current=page]:border-(--qp-sheet-edge) aria-[current=page]:font-[650] forced-colors:border-[Canvas] forced-colors:aria-[current=page]:border-[Highlight]'
</script>

<template>
  <ProjectFrame :slug="slug" :address="address">
    <PageHead :title="settingsWords.title" />

    <div :class="indexed && 'grid gap-x-16 gap-y-7 min-[58.75rem]:grid-cols-[11rem_minmax(0,1fr)]'">
      <nav v-if="indexed" :aria-label="settingsPages.label" class="flex flex-wrap gap-0.5 min-[58.75rem]:sticky min-[58.75rem]:top-6 min-[58.75rem]:-ml-3.5 min-[58.75rem]:flex-col min-[58.75rem]:items-start min-[58.75rem]:self-start">
        <RouterLink :to="{ name: 'project-settings', params: { project: slug } }" :class="entry">
          {{ settingsPages.project }}
        </RouterLink>
        <RouterLink :to="{ name: 'project-members', params: { project: slug } }" :class="entry">
          {{ settingsPages.members }}
        </RouterLink>
      </nav>

      <div class="flex max-w-240 min-w-0 flex-col gap-11">
        <slot />
      </div>
    </div>
  </ProjectFrame>
</template>

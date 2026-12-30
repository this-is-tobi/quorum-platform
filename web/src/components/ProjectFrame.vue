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
import { lookingForProject, projectUnchecked, unknownProject } from '~/lib/words/dashboard'
import { goToProjects } from '~/lib/words/shell'

/**
 * A page of one project, and what is said in its place while the list of projects does not hold the address's. A project the list
 * does not hold yet is waited for before it is said unknown, as the dashboard does, and never is another drawn in its place. The
 * page asks for the project (`useAddressProject`) and gives what it knows of it; the slot is drawn once the list holds it.
 * A page whose words are centred on the ground says these in the middle too (`centred`).
 */
const props = defineProps<{ slug: string, address: ReturnType<typeof useAddressProject>, centred?: boolean }>()

const projects = useProjects()
const state = computed(() => props.address.state.value)
const slow = computed(() => props.address.slow.value)
</script>

<template>
  <section class="flex flex-col gap-6">
    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />

    <section v-else-if="state === 'unknown'" class="flex flex-col gap-3" :class="centred ? 'items-center' : 'items-start'">
      <h1 class="qp-title wrap-anywhere">
        <ShownText :text="unknownProject(slug)" />
      </h1>
      <Button as-child variant="outline" size="sm">
        <RouterLink :to="{ name: 'projects' }">
          {{ goToProjects }}
        </RouterLink>
      </Button>
    </section>

    <section v-else-if="state === 'unread'" class="flex flex-col gap-3">
      <h1 class="qp-title wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <ProblemNotice :message="projectUnchecked(slug)" @reload="address.check()" />
    </section>

    <section v-else-if="state === 'looking'" class="flex flex-col gap-3">
      <h1 class="qp-title wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="slow" :text="lookingForProject(slug)" />
      </p>
      <Skeleton v-if="slow" class="h-24 w-full max-w-3xl" />
    </section>

    <Skeleton v-else-if="state === 'loading' && slow" class="h-40 w-full max-w-3xl" />

    <slot v-else-if="state === 'found'" />
  </section>
</template>
